package store

import (
	"context"
	"errors"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// EmailResponseExists reports whether a message id was processed already.
func (s *Store) EmailResponseExists(ctx context.Context, messageID string) (bool, error) {
	if messageID == "" {
		return false, errors.New("message id required")
	}
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM email_responses WHERE message_id = ?`, messageID).Scan(&n)
	return n > 0, err
}

// RecordEmailResponse stores a processed response e-mail and reports whether
// it was new. A repeated Message-ID is ignored (dedup), not an error.
func (s *Store) RecordEmailResponse(ctx context.Context, r model.EmailResponse) (bool, error) {
	if strings.TrimSpace(r.MessageID) == "" {
		return false, errors.New("message id required")
	}
	if r.Kind == "" {
		return false, errors.New("kind required")
	}
	if r.CreatedAt == "" {
		r.CreatedAt = now()
	}
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO email_responses(
		message_id, job_id, kind, subject, from_addr, received_at, applied_state, new_state, excerpt, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.MessageID, r.JobID, r.Kind, r.Subject, r.FromAddr, r.ReceivedAt,
		r.FromState, r.ToState, r.Excerpt, r.CreatedAt)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MatchEmailResponse gives a recorded e-mail that fitted no job the job of r.
func (s *Store) MatchEmailResponse(ctx context.Context, r model.EmailResponse) error {
	_, err := s.db.ExecContext(ctx, `UPDATE email_responses SET job_id = ?, applied_state = ?, new_state = ? WHERE message_id = ? AND job_id = 0`,
		r.JobID, r.FromState, r.ToState, r.MessageID)
	return err
}

// ListEmailResponses returns the most recent processed response e-mails with
// the matched job's title and company, newest first.
func (s *Store) ListEmailResponses(ctx context.Context, limit int) ([]model.EmailResponse, error) {
	if limit <= 0 {
		limit = 30
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.message_id, r.job_id,
		COALESCE(j.title, ''), COALESCE(j.company, ''), r.kind, r.subject, r.from_addr,
		r.received_at, r.applied_state, r.new_state, r.excerpt, r.created_at
		FROM email_responses r LEFT JOIN jobs j ON j.id = r.job_id
		ORDER BY CASE WHEN r.received_at = '' THEN r.created_at ELSE r.received_at END DESC, r.created_at DESC, r.message_id
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.EmailResponse{}
	for rows.Next() {
		var r model.EmailResponse
		if err := rows.Scan(&r.MessageID, &r.JobID, &r.JobTitle, &r.Company, &r.Kind,
			&r.Subject, &r.FromAddr, &r.ReceivedAt, &r.FromState, &r.ToState, &r.Excerpt, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListResponseTargets returns the jobs a response e-mail can be about: all the
// user applied to. Only those in "applied" or "interview" can be advanced.
func (s *Store) ListResponseTargets(ctx context.Context) ([]model.ResponseTarget, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.title, j.company, j.company_slug, j.url, j.source,
		j.user_state, COALESCE(c.website, ''),
		COALESCE((SELECT MAX(h.at) FROM job_state_history h WHERE h.job_id = j.id AND `+realApplication+`), ''),
		COALESCE((SELECT MAX(h.at) FROM job_state_history h WHERE h.job_id = j.id), ''),
		EXISTS (SELECT 1 FROM email_responses r WHERE r.job_id = j.id AND r.kind = 'rejected')
		FROM jobs j LEFT JOIN companies c ON c.slug = j.company_slug
		WHERE (j.user_state IN (`+sqlStates(model.AppliedStates)+`)
			OR EXISTS (SELECT 1 FROM job_state_history h WHERE h.job_id = j.id AND h.to_state = 'applied'))
			AND j.id NOT IN (SELECT job_id FROM job_merges)
		ORDER BY j.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ResponseTarget{}
	for rows.Next() {
		var t model.ResponseTarget
		var src model.ATS
		if err := rows.Scan(&t.JobID, &t.Title, &t.Company, &t.CompanySlug, &t.URL, &src, &t.State, &t.Website, &t.AppliedAt, &t.ChangedAt, &t.Answered); err != nil {
			return nil, err
		}
		if manyEmployers(src) { // slug, link and website are those of the platform
			t.CompanySlug, t.URL, t.Website = EmployerSlug(t.Company), "", ""
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// EmployerJobTitles returns the titles of the other jobs of an employer, in any
// state and from any source.
func (s *Store) EmployerJobTitles(ctx context.Context, company string, except int64) ([]string, error) {
	key := EmployerSlug(company)
	if key == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT j.title FROM jobs j
		WHERE `+employerExpr+` = ? AND j.id <> ? AND j.id NOT IN (SELECT job_id FROM job_merges)`, key, except)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
