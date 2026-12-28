package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// SyncCompanies makes the companies table mirror the curated list: entries
// are inserted or updated (fetch health is preserved) and companies no longer
// in the list are disabled, not deleted, so their jobs and history survive.
func (s *Store) SyncCompanies(ctx context.Context, list []model.Company) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// User-added companies are not in the curated list and must survive.
	if _, err := tx.ExecContext(ctx, `UPDATE companies SET enabled = 0 WHERE user_added = 0`); err != nil {
		return err
	}
	for _, c := range list {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO companies(slug, name, ats, board, region, country, note, website, countries, keywords, queries, enabled)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT(slug) DO UPDATE SET
				name = excluded.name, ats = excluded.ats, board = excluded.board,
				region = excluded.region, country = excluded.country, note = excluded.note,
				website = excluded.website, countries = excluded.countries, enabled = 1,
				-- A changed board or country filter invalidates cached HTTP validators.
				etag = CASE WHEN companies.board = excluded.board AND companies.ats = excluded.ats AND companies.countries = excluded.countries THEN companies.etag ELSE '' END,
				last_modified = CASE WHEN companies.board = excluded.board AND companies.ats = excluded.ats AND companies.countries = excluded.countries THEN companies.last_modified ELSE '' END`,
			c.Slug, c.Name, string(c.ATS), c.Board, c.Region, c.Country, c.Note, c.Website, strings.Join(c.Countries, ","),
			joinLines(c.Keywords), joinLines(c.Queries))
		if err != nil {
			return err
		}
	}
	// A board the user had added before the list did is fetched once, by the
	// user's own entry. With a country filter the listed one is something else.
	if _, err := tx.ExecContext(ctx, `UPDATE companies SET enabled = 0 WHERE user_added = 0 AND countries = '' AND EXISTS (SELECT 1 FROM companies u
		WHERE u.user_added = 1 AND u.ats = companies.ats AND lower(u.board) = lower(companies.board) AND u.region = companies.region)`); err != nil {
		return err
	}
	return tx.Commit()
}

const companyCols = `slug, name, ats, board, region, country, note, website, countries, keywords, queries, user_added, disabled`

// joinLines / splitLines store string lists in one TEXT column.
func joinLines(l []string) string { return strings.Join(l, "\n") }

func splitLines(s string) []string {
	out := []string{}
	for _, p := range strings.Split(s, "\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func scanCompany(sc interface{ Scan(...any) error }, c *model.Company, extra ...any) error {
	var ats, countries, keywords, queries string
	var userAdded, disabled int
	dst := append([]any{&c.Slug, &c.Name, &ats, &c.Board, &c.Region, &c.Country, &c.Note, &c.Website, &countries, &keywords, &queries, &userAdded, &disabled}, extra...)
	if err := sc.Scan(dst...); err != nil {
		return err
	}
	c.ATS = model.ATS(ats)
	c.Keywords, c.Queries = splitLines(keywords), splitLines(queries)
	c.UserAdded, c.Disabled = userAdded == 1, disabled == 1
	c.Countries = []string{}
	if countries != "" {
		c.Countries = strings.Split(countries, ",")
	}
	return nil
}

// Companies lists the companies "fetch all" should run (enabled, not switched
// off by the user) ordered by name.
func (s *Store) Companies(ctx context.Context) ([]model.Company, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+companyCols+` FROM companies WHERE enabled = 1 AND disabled = 0 ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Company
	for rows.Next() {
		var c model.Company
		if err := scanCompany(rows, &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Company returns one enabled company by slug, even if the user switched it
// off (an explicit "fetch now" still works).
func (s *Store) Company(ctx context.Context, slug string) (model.Company, error) {
	var c model.Company
	err := scanCompany(s.db.QueryRowContext(ctx, `SELECT `+companyCols+` FROM companies WHERE slug = ? AND enabled = 1`, slug), &c)
	return c, err
}

// CompanyBoardTaken reports whether a company on the same ATS, board
// (case-insensitive) and region already exists as user-added or enabled for
// all countries. A listed company would give every job twice; one that is
// listed for some countries only may be added as a whole.
func (s *Store) CompanyBoardTaken(ctx context.Context, ats, board, region string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM companies WHERE (user_added = 1 OR enabled = 1 AND countries = '') AND ats = ? AND lower(board) = lower(?) AND region = ?`,
		ats, board, region).Scan(&n)
	return n > 0, err
}

// KeySlug returns the slug the canonical keys of c are made with: its own, or for a board
// the user added as a whole that of the listed company which reads a part of the same
// board, so an opening on both is one job.
func (s *Store) KeySlug(ctx context.Context, c model.Company) (string, error) {
	if !c.UserAdded {
		return c.Slug, nil
	}
	var slug string
	err := s.db.QueryRowContext(ctx, `SELECT slug FROM companies WHERE user_added = 0 AND countries <> '' AND ats = ? AND lower(board) = lower(?) AND region = ? ORDER BY slug LIMIT 1`,
		string(c.ATS), c.Board, c.Region).Scan(&slug)
	if errors.Is(err, sql.ErrNoRows) {
		return c.Slug, nil
	}
	return slug, err
}

// CopiesApart returns the source ids and the own canonical keys of the openings that both
// sources of one board brought as a job of their own, before KeySlug. The user may have
// worked with either, so they stay two, also when the employer posts one under a new id.
func (s *Store) CopiesApart(ctx context.Context, source model.ATS, slug, keySlug string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.source_id FROM job_sources a JOIN job_sources b ON b.source = a.source AND b.company_slug = ?1 AND b.source_id = a.source_id
		WHERE a.source = ?2 AND a.company_slug = ?3 AND a.job_id <> b.job_id
		UNION SELECT o.canonical_key FROM jobs o WHERE o.canonical_key >= ?4 || '|' AND o.canonical_key < ?4 || '}'
		AND EXISTS (SELECT 1 FROM jobs k WHERE k.canonical_key = ?5 || substr(o.canonical_key, length(?4) + 1))`,
		keySlug, string(source), slug, textnorm.Key(slug), textnorm.Key(keySlug))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// Validators returns the HTTP validators saved from the last successful fetch.
func (s *Store) Validators(ctx context.Context, slug string) (etag, lastModified string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT etag, last_modified FROM companies WHERE slug = ?`, slug).Scan(&etag, &lastModified)
	if err == sql.ErrNoRows {
		err = nil
	}
	return
}

// FetchRecord is the outcome of one company fetch.
type FetchRecord struct {
	StartedAt    string
	DurationMs   int64
	Err          error
	ETag         string // only stored on success
	LastModified string
}

// RecordFetch stores fetch health for a company. On error the previous
// validators and last_success_at are kept.
func (s *Store) RecordFetch(ctx context.Context, slug string, r FetchRecord) error {
	if r.Err != nil {
		_, err := s.db.ExecContext(ctx, `UPDATE companies SET last_fetch_at = ?, last_error = ?, last_duration_ms = ? WHERE slug = ?`,
			r.StartedAt, r.Err.Error(), r.DurationMs, slug)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE companies SET last_fetch_at = ?, last_success_at = ?, last_error = '',
		last_duration_ms = ?, etag = ?, last_modified = ? WHERE slug = ?`,
		r.StartedAt, r.StartedAt, r.DurationMs, r.ETag, r.LastModified, slug)
	return err
}

// ofSource is the jobs of source c. One that two sources of a board share (KeySlug) has the
// slug of the first only.
const ofSource = `(SELECT o.id FROM jobs o WHERE o.company_slug = c.slug
	UNION SELECT s.job_id FROM job_sources s WHERE s.source = c.ats AND s.company_slug = c.slug AND (c.user_added = 1 OR c.countries <> ''))`

// SourceStatuses returns one row per enabled company with job counts.
func (s *Store) SourceStatuses(ctx context.Context) ([]model.SourceStatus, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+companyCols+`, c.last_fetch_at, c.last_success_at, c.last_error, c.last_duration_ms,
			(SELECT COUNT(*) FROM jobs j WHERE j.closed = 0 AND j.id IN `+ofSource+`),
			(SELECT COUNT(*) FROM jobs j WHERE j.closed = 1 AND j.id IN `+ofSource+`),
			(SELECT COUNT(*) FROM jobs j WHERE j.closed = 0 AND j.id IN `+ofSource+` AND c.slug = CASE
				WHEN j.company_slug = c.slug OR EXISTS (SELECT 1 FROM companies e WHERE e.slug = j.company_slug AND e.enabled = 1) THEN j.company_slug
				ELSE (SELECT MIN(p.company_slug) FROM job_sources p JOIN companies e ON e.slug = p.company_slug AND e.enabled = 1 AND e.ats = p.source
					WHERE p.job_id = j.id AND (e.user_added = 1 OR e.countries <> '')) END) -- its first source may be removed
		FROM companies c WHERE c.enabled = 1 ORDER BY c.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SourceStatus
	for rows.Next() {
		var st model.SourceStatus
		if err := scanCompany(rows, &st.Company, &st.LastFetchAt, &st.LastSuccessAt, &st.LastError, &st.LastDuration, &st.JobCount, &st.ClosedCount, &st.OwnCount); err != nil {
			return nil, err
		}
		st.Kind = st.Company.ATS.Kind()
		out = append(out, st)
	}
	return out, rows.Err()
}

// ErrBadSource is returned for invalid user input on source management calls.
var ErrBadSource = errors.New("invalid source")

// SetCompanyDisabled switches a source off or on for "fetch all" runs.
func (s *Store) SetCompanyDisabled(ctx context.Context, slug string, disabled bool) error {
	v := 0
	if disabled {
		v = 1
	}
	r, err := s.db.ExecContext(ctx, `UPDATE companies SET disabled = ? WHERE slug = ? AND enabled = 1`, v, slug)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SetCompanyConfig stores the user's keyword filter and sub-queries. The HTTP
// validators are dropped: a 304 would keep the postings the old filter chose.
func (s *Store) SetCompanyConfig(ctx context.Context, slug string, keywords, queries []string) error {
	r, err := s.db.ExecContext(ctx, `UPDATE companies SET keywords = ?, queries = ?, etag = '', last_modified = ''
		WHERE slug = ? AND enabled = 1`,
		joinLines(keywords), joinLines(queries), slug)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// AddUserCompany inserts a user-added company. The slug must be unused.
func (s *Store) AddUserCompany(ctx context.Context, c model.Company) error {
	if c.Slug == "" || c.Name == "" || c.ATS == "" || c.Board == "" {
		return fmt.Errorf("%w: slug, name, ats and board are required", ErrBadSource)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO companies(slug, name, ats, board, region, country, note, website, countries, keywords, queries, user_added, enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 1)`,
		c.Slug, c.Name, string(c.ATS), c.Board, c.Region, c.Country, c.Note, c.Website, strings.Join(c.Countries, ","),
		joinLines(c.Keywords), joinLines(c.Queries))
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return fmt.Errorf("%w: slug %q already exists", ErrBadSource, c.Slug)
	}
	return err
}

// RemoveUserCompany deletes a user-added company (its jobs are kept but the
// postings stop being refreshed; the quality scan marks them as old in time).
func (s *Store) RemoveUserCompany(ctx context.Context, slug string) error {
	co, cerr := s.Company(ctx, slug)
	r, err := s.db.ExecContext(ctx, `DELETE FROM companies WHERE slug = ? AND user_added = 1`, slug)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: %q is not a user-added company", ErrBadSource, slug)
	}
	if cerr == nil { // for BoardBefore
		_ = s.SetSetting(ctx, removedBoard+slug, boardID(co)+"\n"+co.Name)
	}
	return nil
}

const removedBoard = "removed_board."

func boardID(c model.Company) string {
	return string(c.ATS) + "|" + c.Region + "|" + strings.ToLower(c.Board)
}

// BoardBefore reports whether the source removed last under the slug of c read the same
// board, and the name it had. "a.b" and "a-b" share a slug.
func (s *Store) BoardBefore(ctx context.Context, c model.Company) (name string, same bool) {
	v, err := s.GetSetting(ctx, removedBoard+c.Slug)
	if err != nil {
		return "", false
	}
	id, name, _ := strings.Cut(v, "\n")
	return name, id == boardID(c)
}

// LastSuccess returns the last successful fetch time of a company ("" if never).
func (s *Store) LastSuccess(ctx context.Context, slug string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT last_success_at FROM companies WHERE slug = ?`, slug).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// KnownSourceIDs returns the source ids already stored for a company, so an
// adapter can skip expensive per-posting detail requests for known postings.
func (s *Store) KnownSourceIDs(ctx context.Context, source model.ATS, slug string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source_id FROM job_sources WHERE source = ? AND company_slug = ?`, string(source), slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// TrackedSourceIDs returns the source ids of a company whose job the user saved
// or went further with.
func (s *Store) TrackedSourceIDs(ctx context.Context, source model.ATS, slug string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.source_id FROM job_sources s JOIN jobs j ON j.id = s.job_id
		WHERE s.source = ? AND s.company_slug = ? AND j.user_state NOT IN ('new', 'hidden')`, string(source), slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ThinSourceIDs returns the stored source ids whose job has a description
// shorter than minLen, so an adapter can ask for a detail that failed before, and
// those past their deadline: one that is still listed may have been extended.
func (s *Store) ThinSourceIDs(ctx context.Context, source model.ATS, slug string, minLen int, now time.Time) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.source_id FROM job_sources s JOIN jobs j ON j.id = s.job_id
		WHERE s.source = ? AND s.company_slug = ? AND (length(TRIM(j.description_text)) < ?
			OR j.deadline_at <> '' AND j.deadline_at < ? AND j.closed = 0)`, string(source), slug, minLen, model.FormatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ExpireStale deactivates the postings of a feed source that have not been
// seen since cutoff, though the source has answered without them since missedBy at least
// (this answer came at seenAt), and closes jobs left without an active posting. Feed
// sources never see a "complete" listing, so absence alone proves nothing;
// a long absence is the only closing signal.
func (s *Store) ExpireStale(ctx context.Context, source model.ATS, slug, seenAt, cutoff, missedBy string) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET missed_at = CASE WHEN last_seen_at < ?3 THEN ?3 ELSE '' END
		WHERE source = ?1 AND company_slug = ?2 AND active = 1 AND (last_seen_at < ?3) = (missed_at = '')`, string(source), slug, seenAt); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET active = 0 WHERE source = ? AND company_slug = ? AND active = 1 AND last_seen_at < ? AND missed_at <= ?`,
		string(source), slug, cutoff, missedBy); err != nil {
		return 0, err
	}
	r, err := tx.ExecContext(ctx, `UPDATE jobs SET `+closeJob+` WHERE closed = 0
		AND id IN (SELECT job_id FROM job_sources WHERE source = ? AND company_slug = ?)
		`+noActivePosting, string(source), slug)
	if err != nil {
		return 0, err
	}
	if err := followMerged(ctx, tx, `c.id IN (SELECT job_id FROM job_sources WHERE source = ? AND company_slug = ?)`, string(source), slug); err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return int(n), tx.Commit()
}
