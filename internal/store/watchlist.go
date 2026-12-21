package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// ErrBadWatchlist is returned for invalid watchlist input.
var ErrBadWatchlist = errors.New("invalid watchlist entry")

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
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO watched_companies(company_slug, company_name) VALUES (?, ?)
		ON CONFLICT(company_slug) DO UPDATE SET
			company_name = CASE WHEN excluded.company_name <> '' THEN excluded.company_name ELSE watched_companies.company_name END`,
		slug, name)
	return err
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
			(SELECT COUNT(*) FROM jobs j WHERE j.company_slug = w.company_slug AND j.closed = 0 AND j.id NOT IN (SELECT job_id FROM job_merges))
		FROM watched_companies w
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

// NewWatchedJobs returns open jobs of watched employers that were first seen
// at or after since, oldest first. WatchedName is the watchlist name when set,
// otherwise the job's own company name.
func (s *Store) NewWatchedJobs(ctx context.Context, since string) ([]model.WatchedJob, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT j.id, j.title, j.company, j.company_slug,
			COALESCE(NULLIF(w.company_name, ''), j.company)
		FROM jobs j
		JOIN watched_companies w ON w.company_slug = j.company_slug
		WHERE j.closed = 0 AND j.first_seen_at >= ? AND j.id NOT IN (SELECT job_id FROM job_merges)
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
