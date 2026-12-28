package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// applicationColumns is the column list every application read-back uses.
const applicationColumns = `id, job_id, status, lang, selection, bullets, letter, answers, template, profile_version, profile_variant, pdf_path, created_at, updated_at, posting_changed`

// scanApplicationRow scans one application row into r.
func scanApplicationRow(row *sql.Row, r *model.ApplicationRow) error {
	return row.Scan(&r.ID, &r.JobID, &r.Status, &r.Lang, &r.Selection, &r.Bullets, &r.Letter, &r.Answers, &r.Template, &r.ProfileVersion, &r.ProfileVariant, &r.PDFPath, &r.CreatedAt, &r.UpdatedAt, &r.PostingChanged)
}

// GetApplication returns the application of a job, or ErrNotFound.
func (s *Store) GetApplication(ctx context.Context, jobID int64) (model.ApplicationRow, error) {
	var r model.ApplicationRow
	err := scanApplicationRow(s.db.QueryRowContext(ctx, `SELECT `+applicationColumns+` FROM applications WHERE job_id = ?`, jobID), &r)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// SaveApplication inserts or replaces the application of r.JobID and returns
// its row (with ID and timestamps filled in). The upsert and the read-back run
// in one short transaction, so a concurrent delete cannot make a committed
// save look failed or hand back another writer's row. Nothing else may touch
// the database while the transaction is open: the pool has one connection.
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
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO applications(job_id, status, lang, selection, bullets, letter, answers, template, profile_version, profile_variant, pdf_path, created_at, updated_at, posting_changed)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(job_id) DO UPDATE SET status=excluded.status, lang=excluded.lang, selection=excluded.selection, bullets=excluded.bullets,
			letter=excluded.letter, answers=excluded.answers, template=excluded.template, profile_version=excluded.profile_version,
			profile_variant=excluded.profile_variant, pdf_path=excluded.pdf_path, updated_at=excluded.updated_at, posting_changed=excluded.posting_changed`,
		r.JobID, r.Status, r.Lang, r.Selection, r.Bullets, r.Letter, r.Answers, r.Template, r.ProfileVersion, r.ProfileVariant, r.PDFPath, r.CreatedAt, r.UpdatedAt, r.PostingChanged); err != nil {
		return r, err
	}
	err = scanApplicationRow(tx.QueryRowContext(ctx, `SELECT `+applicationColumns+` FROM applications WHERE job_id = ?`, r.JobID), &r)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	return r, tx.Commit()
}

// DeleteApplication removes the application of a job.
func (s *Store) DeleteApplication(ctx context.Context, jobID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM applications WHERE job_id = ?`, jobID)
	return err
}

// ReplaceAnswers stores the answers of a package if they are still was. It is no edit of
// the user, so the package keeps its place in the list.
func (s *Store) ReplaceAnswers(ctx context.Context, jobID int64, was, now string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE applications SET answers = ? WHERE job_id = ? AND answers = ?`, now, jobID, was)
	return err
}

// ListApplications lists applications with the job fields the list shows,
// most recently updated first.
func (s *Store) ListApplications(ctx context.Context) ([]model.ApplicationSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.job_id, a.status, a.lang, a.updated_at, a.pdf_path, a.profile_version, a.profile_variant,
		j.title, j.company, `+liveAddress("url")+`, `+liveAddress("apply_url")+`, COALESCE(NULLIF(t.deadline_at, ''), j.deadline_at), j.user_state
		FROM applications a JOIN jobs j ON j.id = a.job_id LEFT JOIN job_tracking t ON t.job_id = j.id ORDER BY a.updated_at DESC`)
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
