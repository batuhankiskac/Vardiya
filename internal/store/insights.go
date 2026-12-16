package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// InsightRow is the light projection of a job the insights aggregations need
// (no description text): enough to count, bucket and filter in Go.
type InsightRow struct {
	ID               int64
	Title            string
	Company          string
	CompanySlug      string
	Source           string
	RoleCategory     string
	EmploymentType   string
	City             string
	Country          string
	Remote           string
	FirstSeenAt      string
	DeadlineAt       string
	Closed           bool
	UserState        string
	MatchStatus      string
	MatchScore       float64
	ExtractionStatus string
	SkillsRequired   []string
	SkillsNice       []string
	// AppStatus is the status of the job's application package ("" = none).
	AppStatus string
}

// InsightRows loads every job (or only those of one company slug when
// companySlug is not empty), newest first seen first.
func (s *Store) InsightRows(ctx context.Context, companySlug string) ([]InsightRow, error) {
	q := `SELECT j.id, j.title, j.company, j.company_slug, j.source, j.role_category, j.employment_type, j.city, j.country, j.remote,
		j.first_seen_at, j.deadline_at, j.closed, j.user_state, j.match_status, COALESCE(j.match_score, 0), j.extraction_status,
		COALESCE(j.skills_required,''), COALESCE(j.skills_nice,''),
		COALESCE((SELECT a.status FROM applications a WHERE a.job_id = j.id), '')
		FROM jobs j`
	var args []any
	if companySlug != "" {
		q += ` WHERE j.company_slug = ?`
		args = append(args, companySlug)
	}
	q += ` ORDER BY j.first_seen_at DESC, j.id DESC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InsightRow
	for rows.Next() {
		var r InsightRow
		var closed int
		var req, nice string
		if err := rows.Scan(&r.ID, &r.Title, &r.Company, &r.CompanySlug, &r.Source, &r.RoleCategory, &r.EmploymentType, &r.City, &r.Country, &r.Remote,
			&r.FirstSeenAt, &r.DeadlineAt, &closed, &r.UserState, &r.MatchStatus, &r.MatchScore, &r.ExtractionStatus, &req, &nice, &r.AppStatus); err != nil {
			return nil, err
		}
		r.Closed = closed == 1
		r.SkillsRequired, r.SkillsNice = decodeList(req), decodeList(nice)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- learning plans --------------------------------------------------

// PlanRow is one stored learning plan (JSON bodies are opaque here).
type PlanRow struct {
	SkillKey       string
	Skill          string
	Plan           string
	Progress       string
	Saved          bool
	ProfileVersion string
	CreatedAt      string
	UpdatedAt      string
}

const planCols = `skill_key, skill, plan, progress, saved, profile_version, created_at, updated_at`

func scanPlan(sc interface{ Scan(...any) error }) (PlanRow, error) {
	var r PlanRow
	var saved int
	err := sc.Scan(&r.SkillKey, &r.Skill, &r.Plan, &r.Progress, &saved, &r.ProfileVersion, &r.CreatedAt, &r.UpdatedAt)
	r.Saved = saved == 1
	return r, err
}

// GetPlan returns the plan of a skill key, or ErrNotFound.
func (s *Store) GetPlan(ctx context.Context, key string) (PlanRow, error) {
	r, err := scanPlan(s.db.QueryRowContext(ctx, `SELECT `+planCols+` FROM learning_plans WHERE skill_key = ?`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// ListPlans lists plans, most recently touched first; savedOnly hides
// unsaved suggestions.
func (s *Store) ListPlans(ctx context.Context, savedOnly bool) ([]PlanRow, error) {
	q := `SELECT ` + planCols + ` FROM learning_plans`
	if savedOnly {
		q += ` WHERE saved = 1`
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlanRow{}
	for rows.Next() {
		r, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PutPlan inserts or replaces the plan body of a skill. A regenerated plan
// resets progress but keeps the saved flag.
func (s *Store) PutPlan(ctx context.Context, r PlanRow) error {
	now := time.Now().UTC().Format(model.TimeFormat)
	_, err := s.db.ExecContext(ctx, `INSERT INTO learning_plans(skill_key, skill, plan, progress, saved, profile_version, created_at, updated_at)
		VALUES (?,?,?,'[]',?,?,?,?)
		ON CONFLICT(skill_key) DO UPDATE SET skill=excluded.skill, plan=excluded.plan, progress='[]', profile_version=excluded.profile_version, updated_at=excluded.updated_at`,
		r.SkillKey, r.Skill, r.Plan, b2i(r.Saved), r.ProfileVersion, now, now)
	return err
}

// SetPlanSaved flips the saved flag.
func (s *Store) SetPlanSaved(ctx context.Context, key string, saved bool) error {
	return s.planExec(ctx, `UPDATE learning_plans SET saved = ?, updated_at = ? WHERE skill_key = ?`, b2i(saved), nowStr(), key)
}

// SetPlanProgress stores the JSON list of finished task IDs.
func (s *Store) SetPlanProgress(ctx context.Context, key, progress string) error {
	return s.planExec(ctx, `UPDATE learning_plans SET progress = ?, updated_at = ? WHERE skill_key = ?`, progress, nowStr(), key)
}

// DeletePlan removes a plan.
func (s *Store) DeletePlan(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM learning_plans WHERE skill_key = ?`, key)
	return err
}

func (s *Store) planExec(ctx context.Context, q string, args ...any) error {
	r, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func nowStr() string { return time.Now().UTC().Format(model.TimeFormat) }

// ---- interview prep --------------------------------------------------

// PrepRow is the stored interview prep of a job (opaque JSON body).
type PrepRow struct {
	JobID          int64
	Data           string
	ProfileVersion string
	CreatedAt      string
	UpdatedAt      string
}

// GetPrep returns the interview prep of a job, or ErrNotFound.
func (s *Store) GetPrep(ctx context.Context, jobID int64) (PrepRow, error) {
	var r PrepRow
	err := s.db.QueryRowContext(ctx, `SELECT job_id, data, profile_version, created_at, updated_at FROM interview_prep WHERE job_id = ?`, jobID).
		Scan(&r.JobID, &r.Data, &r.ProfileVersion, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// PutPrep inserts or replaces the prep of a job.
func (s *Store) PutPrep(ctx context.Context, r PrepRow) error {
	now := nowStr()
	_, err := s.db.ExecContext(ctx, `INSERT INTO interview_prep(job_id, data, profile_version, created_at, updated_at) VALUES (?,?,?,?,?)
		ON CONFLICT(job_id) DO UPDATE SET data=excluded.data, profile_version=excluded.profile_version, updated_at=excluded.updated_at`,
		r.JobID, r.Data, r.ProfileVersion, now, now)
	return err
}

// DeletePrep removes the prep of a job.
func (s *Store) DeletePrep(ctx context.Context, jobID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM interview_prep WHERE job_id = ?`, jobID)
	return err
}

// ---- company notes ---------------------------------------------------

// CompanyNotes returns the user's notes about a company ("" when none).
func (s *Store) CompanyNotes(ctx context.Context, slug string) (string, error) {
	var n string
	err := s.db.QueryRowContext(ctx, `SELECT notes FROM company_notes WHERE company_slug = ?`, slug).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return n, err
}

// SetCompanyNotes stores the notes of a company; empty notes delete the row.
func (s *Store) SetCompanyNotes(ctx context.Context, slug, notes string) error {
	if notes == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM company_notes WHERE company_slug = ?`, slug)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO company_notes(company_slug, notes, updated_at) VALUES (?,?,?)
		ON CONFLICT(company_slug) DO UPDATE SET notes=excluded.notes, updated_at=excluded.updated_at`, slug, notes, nowStr())
	return err
}
