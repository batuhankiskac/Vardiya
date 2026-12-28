package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/quality"
)

// ErrBadWatchlist is returned for invalid watchlist input.
var ErrBadWatchlist = errors.New("invalid watchlist entry")

// manyEmployers: the jobs of this source carry the source's company slug, not
// the employer's (Youthall stores the employer's).
func manyEmployers(a model.ATS) bool { return a.IsFeed() && a != model.ATSYouthall }

// EmployerSlug is the key of an employer in the watchlist, the notes and the
// company filter: its name without spaces, punctuation and the legal form, which one board
// writes and the other does not. A job's company slug differs by where the job was found
// ("dreamgames", "kariyer", "manual-acme").
func EmployerSlug(company string) string {
	return strings.ReplaceAll(quality.CompanyName(company), " ", "")
}

// employerExpr is EmployerSlug for job j.
const employerExpr = `COALESCE(NULLIF(vardiya_employer(j.company), ''), j.company_slug)`

// jobKey starts the key of one job whose source does not name the employer.
const jobKey = "job:"

// EmployerKey is the key of the company card and notes of a job. Postings of a source
// that hides the employer (İŞKUR) all carry the source's name: each is on its own.
func (s *Store) EmployerKey(ctx context.Context, j model.Job) string {
	hidden := j.Source.IsFeed() && EmployerSlug(string(j.Source)) == j.EmployerSlug
	if !hidden && j.Source.IsFeed() && !strings.HasPrefix(string(j.Source), model.DeclPrefix) { // the user's own source may be that of one employer
		if cs, err := s.SourceStatuses(ctx); err == nil {
			hidden = slices.ContainsFunc(cs, func(c model.SourceStatus) bool {
				return c.Company.ATS == j.Source && c.Company.Slug == j.CompanySlug && EmployerSlug(c.Company.Name) == j.EmployerSlug
			})
		}
	}
	if hidden && j.Source != model.ATSYouthall {
		return jobKey + strconv.FormatInt(j.ID, 10)
	}
	return j.EmployerSlug
}

// ofEmployer is the condition for the jobs j of an EmployerKey, which is its value.
const ofEmployer = `CASE WHEN ?1 LIKE '` + jobKey + `%' THEN '` + jobKey + `' || j.id ELSE ` + employerExpr + ` END = ?1`

func cleanWatchSlug(slug string) (string, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return "", fmt.Errorf("%w: company slug is required", ErrBadWatchlist)
	}
	return slug, nil
}

// AddWatchedCompany adds an employer to the watchlist or updates its display
// name. An empty name keeps the existing name (or stays empty for a new row).
func (s *Store) AddWatchedCompany(ctx context.Context, slug, name string) error {
	slug, err := cleanWatchSlug(slug)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	// Given the company slug of a job, the entry is about that job's employer.
	var k string
	switch err := s.db.QueryRowContext(ctx, `SELECT `+employerExpr+` FROM jobs j WHERE j.company_slug = ? AND j.company = ? LIMIT 1`, slug, name).Scan(&k); {
	case err == nil:
		slug = k
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO watched_companies(company_slug, company_name) VALUES (?, ?)
		ON CONFLICT(company_slug) DO UPDATE SET
			company_name = CASE WHEN excluded.company_name <> '' THEN excluded.company_name ELSE watched_companies.company_name END`,
		slug, name)
	return err
}

// RenameEmployer gives the jobs of a board the user adds again its new name. The note and
// the watchlist entry of the old one follow, unless other jobs still carry it. A job that a
// listed source of the board has too keeps the name used there, see the upsert in jobs.go.
func (s *Store) RenameEmployer(ctx context.Context, source model.ATS, slug, name string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const ofBoard = ` FROM jobs j WHERE j.company_slug = ?2 AND j.id IN (SELECT job_id FROM job_sources WHERE source = ?1 AND company_slug = ?2)
		AND NOT EXISTS (SELECT 1 FROM job_sources l JOIN companies c ON c.slug = l.company_slug AND c.user_added = 0 AND c.countries <> '' AND c.enabled = 1 AND c.disabled = 0
			WHERE l.job_id = j.id AND l.source = ?1 AND l.active = 1 AND l.company_slug <> ?2)`
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT `+employerExpr+ofBoard, string(source), slug)
	if err != nil {
		return err
	}
	var old []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		old = append(old, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, q := range []string{`UPDATE jobs SET company = ?3 WHERE id IN (SELECT j.id` + ofBoard + `)`,
		`UPDATE jobs_fts SET company = vardiya_fold(?3) WHERE rowid IN (SELECT j.id` + ofBoard + `)`} {
		if _, err := tx.ExecContext(ctx, q, string(source), slug, name); err != nil {
			return err
		}
	}
	key := EmployerSlug(name)
	for _, k := range old {
		if k == key || key == "" {
			continue
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs j WHERE `+employerExpr+` = ?`, k).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		for _, q := range []string{
			`INSERT INTO company_notes(company_slug, notes, updated_at) SELECT ?2, notes, updated_at FROM company_notes WHERE company_slug = ?1
				ON CONFLICT(company_slug) DO UPDATE SET notes = company_notes.notes || char(10) || char(10) || excluded.notes, updated_at = max(company_notes.updated_at, excluded.updated_at)`,
			`DELETE FROM company_notes WHERE company_slug = ?1 AND ?2 <> ''`,
		} {
			if _, err := tx.ExecContext(ctx, q, k, key); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE watched_companies SET company_slug = ?2, company_name = ?3 WHERE company_slug = ?1`, k, key, name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM watched_companies WHERE company_slug = ?`, k); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RemoveWatchedCompany stops watching an employer. Removing an absent slug is
// a no-op.
func (s *Store) RemoveWatchedCompany(ctx context.Context, slug string) error {
	slug, err := cleanWatchSlug(slug)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM watched_companies WHERE company_slug = ?`, slug)
	return err
}

// ListWatchedCompanies returns the watched employers with their current open
// job counts, ordered by display name.
func (s *Store) ListWatchedCompanies(ctx context.Context) ([]model.WatchedCompany, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT w.company_slug, w.company_name, w.created_at,
			COALESCE(o.n, 0)
		FROM watched_companies w
		LEFT JOIN (SELECT `+employerExpr+` AS slug, COUNT(*) AS n FROM jobs j
			WHERE j.closed = 0 AND j.id NOT IN (SELECT job_id FROM job_merges) GROUP BY 1) o ON o.slug = w.company_slug
		ORDER BY CASE WHEN w.company_name <> '' THEN w.company_name ELSE w.company_slug END COLLATE NOCASE, w.company_slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.WatchedCompany{}
	for rows.Next() {
		var w model.WatchedCompany
		if err := rows.Scan(&w.Slug, &w.Name, &w.CreatedAt, &w.OpenJobs); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// IsWatchedCompany reports whether the employer slug is on the watchlist.
func (s *Store) IsWatchedCompany(ctx context.Context, slug string) (bool, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return false, nil
	}
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM watched_companies WHERE company_slug = ?`, slug).Scan(&n)
	return n > 0, err
}

// NewWatchedJobs returns open, untriaged jobs of watched employers that were first seen
// at or after since, oldest first. WatchedName is the watchlist name when set,
// otherwise the job's own company name.
func (s *Store) NewWatchedJobs(ctx context.Context, since string) ([]model.WatchedJob, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT j.id, j.title, j.company, j.company_slug,
			COALESCE(NULLIF(w.company_name, ''), j.company)
		FROM jobs j
		JOIN watched_companies w ON w.company_slug = `+employerExpr+`
		WHERE j.closed = 0 AND j.user_state = 'new' AND j.first_seen_at >= ? AND j.id NOT IN (SELECT job_id FROM job_merges)
		ORDER BY j.first_seen_at, j.id`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.WatchedJob{}
	for rows.Next() {
		var j model.WatchedJob
		if err := rows.Scan(&j.ID, &j.Title, &j.Company, &j.CompanySlug, &j.WatchedName); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
