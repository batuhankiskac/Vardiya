package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// GetApplication returns the application of a job, or ErrNotFound.
func (s *Store) GetApplication(ctx context.Context, jobID int64) (model.ApplicationRow, error) {
	var r model.ApplicationRow
	err := s.db.QueryRowContext(ctx, `SELECT id, job_id, status, lang, selection, bullets, letter, answers, template, profile_version, profile_variant, pdf_path, created_at, updated_at
		FROM applications WHERE job_id = ?`, jobID).Scan(&r.ID, &r.JobID, &r.Status, &r.Lang, &r.Selection, &r.Bullets, &r.Letter, &r.Answers, &r.Template, &r.ProfileVersion, &r.ProfileVariant, &r.PDFPath, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// SaveApplication inserts or replaces the application of r.JobID and returns
// its row (with ID and timestamps filled in).
func (s *Store) SaveApplication(ctx context.Context, r model.ApplicationRow) (model.ApplicationRow, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	r.UpdatedAt = now
	if r.CreatedAt == "" {
		r.CreatedAt = now
	}
	if r.Status == "" {
		r.Status = "draft"
	}
	if r.Template == "" {
		r.Template = "classic"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO applications(job_id, status, lang, selection, bullets, letter, answers, template, profile_version, profile_variant, pdf_path, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(job_id) DO UPDATE SET status=excluded.status, lang=excluded.lang, selection=excluded.selection, bullets=excluded.bullets,
			letter=excluded.letter, answers=excluded.answers, template=excluded.template, profile_version=excluded.profile_version,
			profile_variant=excluded.profile_variant, pdf_path=excluded.pdf_path, updated_at=excluded.updated_at`,
		r.JobID, r.Status, r.Lang, r.Selection, r.Bullets, r.Letter, r.Answers, r.Template, r.ProfileVersion, r.ProfileVariant, r.PDFPath, r.CreatedAt, r.UpdatedAt)
	if err != nil {
		return r, err
	}
	return s.GetApplication(ctx, r.JobID)
}

// DeleteApplication removes the application of a job.
func (s *Store) DeleteApplication(ctx context.Context, jobID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM applications WHERE job_id = ?`, jobID)
	return err
}

// ListApplications lists applications with the job fields the list shows,
// most recently updated first.
func (s *Store) ListApplications(ctx context.Context) ([]model.ApplicationSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.job_id, a.status, a.lang, a.updated_at, a.pdf_path, a.profile_version, a.profile_variant,
		j.title, j.company, j.url, j.apply_url, j.deadline_at, j.user_state
		FROM applications a JOIN jobs j ON j.id = a.job_id ORDER BY a.updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ApplicationSummary{}
	for rows.Next() {
		var a model.ApplicationSummary
		if err := rows.Scan(&a.ID, &a.JobID, &a.Status, &a.Lang, &a.UpdatedAt, &a.PDFPath, &a.ProfileVersion, &a.ProfileVariant, &a.Title, &a.Company, &a.URL, &a.ApplyURL, &a.DeadlineAt, &a.UserState); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
