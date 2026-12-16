package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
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
	if _, err := tx.ExecContext(ctx, `UPDATE companies SET enabled = 0`); err != nil {
		return err
	}
	for _, c := range list {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO companies(slug, name, ats, board, region, country, note, website, countries, enabled)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
			ON CONFLICT(slug) DO UPDATE SET
				name = excluded.name, ats = excluded.ats, board = excluded.board,
				region = excluded.region, country = excluded.country, note = excluded.note,
				website = excluded.website, countries = excluded.countries, enabled = 1,
				-- A changed board invalidates cached HTTP validators.
				etag = CASE WHEN companies.board = excluded.board AND companies.ats = excluded.ats THEN companies.etag ELSE '' END,
				last_modified = CASE WHEN companies.board = excluded.board AND companies.ats = excluded.ats THEN companies.last_modified ELSE '' END`,
			c.Slug, c.Name, string(c.ATS), c.Board, c.Region, c.Country, c.Note, c.Website, strings.Join(c.Countries, ","))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

const companyCols = `slug, name, ats, board, region, country, note, website, countries`

func scanCompany(sc interface{ Scan(...any) error }, c *model.Company, extra ...any) error {
	var ats, countries string
	dst := append([]any{&c.Slug, &c.Name, &ats, &c.Board, &c.Region, &c.Country, &c.Note, &c.Website, &countries}, extra...)
	if err := sc.Scan(dst...); err != nil {
		return err
	}
	c.ATS = model.ATS(ats)
	c.Countries = []string{}
	if countries != "" {
		c.Countries = strings.Split(countries, ",")
	}
	return nil
}

// Companies lists enabled companies ordered by name.
func (s *Store) Companies(ctx context.Context) ([]model.Company, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+companyCols+` FROM companies WHERE enabled = 1 ORDER BY name COLLATE NOCASE`)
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

// Company returns one enabled company by slug.
func (s *Store) Company(ctx context.Context, slug string) (model.Company, error) {
	var c model.Company
	err := scanCompany(s.db.QueryRowContext(ctx, `SELECT `+companyCols+` FROM companies WHERE slug = ? AND enabled = 1`, slug), &c)
	return c, err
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

// SourceStatuses returns one row per enabled company with job counts.
func (s *Store) SourceStatuses(ctx context.Context) ([]model.SourceStatus, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+companyCols+`, c.last_fetch_at, c.last_success_at, c.last_error, c.last_duration_ms,
			(SELECT COUNT(*) FROM jobs j WHERE j.company_slug = c.slug AND j.closed = 0),
			(SELECT COUNT(*) FROM jobs j WHERE j.company_slug = c.slug AND j.closed = 1)
		FROM companies c WHERE c.enabled = 1 ORDER BY c.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SourceStatus
	for rows.Next() {
		var st model.SourceStatus
		if err := scanCompany(rows, &st.Company, &st.LastFetchAt, &st.LastSuccessAt, &st.LastError, &st.LastDuration, &st.JobCount, &st.ClosedCount); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}
