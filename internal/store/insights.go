package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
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
	LocationText     string // "" when the user corrected the city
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
	q := `SELECT j.id, j.title, j.company, j.company_slug, j.source, j.role_category, j.employment_type, j.city,
		CASE WHEN j.field_src LIKE '%"city":"` + SrcUser + `"%' THEN '' ELSE j.location_text END, j.country, j.remote,
		j.first_seen_at, COALESCE(NULLIF((SELECT t.deadline_at FROM job_tracking t WHERE t.job_id = j.id), ''), j.deadline_at), j.closed, j.user_state, j.match_status, COALESCE(j.match_score, 0), j.extraction_status,
		COALESCE(j.skills_required,''), COALESCE(j.skills_nice,''),
		COALESCE((SELECT a.status FROM applications a WHERE a.job_id = j.id), '')
		FROM jobs j WHERE j.id NOT IN (SELECT job_id FROM job_merges)`
	var args []any
	if companySlug != "" {
		q += ` AND ` + ofEmployer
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
		if err := rows.Scan(&r.ID, &r.Title, &r.Company, &r.CompanySlug, &r.Source, &r.RoleCategory, &r.EmploymentType, &r.City, &r.LocationText, &r.Country, &r.Remote,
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
	PostingChanged bool // the employer rewrote the posting since
}

// GetPrep returns the interview prep of a job or else of a copy merged into
// it (undoing the merge gives it back), or ErrNotFound.
func (s *Store) GetPrep(ctx context.Context, jobID int64) (PrepRow, error) {
	var r PrepRow
	err := s.db.QueryRowContext(ctx, `SELECT job_id, data, profile_version, created_at, updated_at, posting_changed FROM interview_prep
		WHERE job_id = ?1 OR job_id IN (SELECT job_id FROM job_merges WHERE into_id = ?1)
		ORDER BY job_id <> ?1, updated_at DESC LIMIT 1`, jobID).
		Scan(&r.JobID, &r.Data, &r.ProfileVersion, &r.CreatedAt, &r.UpdatedAt, &r.PostingChanged)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// PutPrep inserts or replaces the prep of a job.
func (s *Store) PutPrep(ctx context.Context, r PrepRow) error {
	now := nowStr()
	_, err := s.db.ExecContext(ctx, `INSERT INTO interview_prep(job_id, data, profile_version, created_at, updated_at, posting_changed) VALUES (?,?,?,?,?,?)
		ON CONFLICT(job_id) DO UPDATE SET data=excluded.data, profile_version=excluded.profile_version, updated_at=excluded.updated_at, posting_changed=excluded.posting_changed`,
		r.JobID, r.Data, r.ProfileVersion, now, now, r.PostingChanged)
	return err
}

// PrepOrigin names the preparation of a merged copy as it was when another was made from it.
type PrepOrigin struct {
	JobID int64  `json:"job"`
	Sum   string `json:"sum"` // of its data
}

// Origin returns r as the origin of another preparation.
func (r PrepRow) Origin() PrepOrigin {
	sum := sha256.Sum256([]byte(r.Data))
	return PrepOrigin{r.JobID, hex.EncodeToString(sum[:8])}
}

// DeletePrep removes the prep that GetPrep shows and those of merged copies it was made
// from, unless one was worked on since. Another prep of a copy, which nobody has seen
// here, is shown next.
func (s *Store) DeletePrep(ctx context.Context, jobID int64, origins []PrepOrigin) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM interview_prep
		WHERE job_id = (SELECT job_id FROM interview_prep
			WHERE job_id = ?1 OR job_id IN (SELECT job_id FROM job_merges WHERE into_id = ?1)
			ORDER BY job_id <> ?1, updated_at DESC LIMIT 1)`, jobID); err != nil {
		return err
	}
	for _, o := range origins {
		r := PrepRow{JobID: o.JobID}
		err := tx.QueryRowContext(ctx, `SELECT data FROM interview_prep WHERE job_id = ? AND job_id IN (SELECT job_id FROM job_merges WHERE into_id = ?)`, o.JobID, jobID).Scan(&r.Data)
		if errors.Is(err, sql.ErrNoRows) || err == nil && r.Origin() != o {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM interview_prep WHERE job_id = ?`, o.JobID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---- company card history --------------------------------------------

// CompanyTransitionRow is one recorded user-state change of a company's job.
type CompanyTransitionRow struct {
	JobID    int64
	JobTitle string
	From     string
	To       string
	At       string
}

// CompanyReachedStates returns, for every job of a company slug, the distinct
// states it ever reached: the job's current user_state plus every
// job_state_history to_state. Jobs without history still carry their current
// state.
func (s *Store) CompanyReachedStates(ctx context.Context, slug string) (map[int64][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.user_state FROM jobs j WHERE `+ofEmployer+` AND j.id NOT IN (SELECT job_id FROM job_merges)
		UNION ALL
		SELECT h.job_id, h.to_state FROM job_state_history h JOIN jobs j ON j.id = h.job_id WHERE `+ofEmployer+` AND j.id NOT IN (SELECT job_id FROM job_merges)
		UNION ALL
		SELECT m.into_id, h.to_state FROM job_state_history h JOIN job_merges m ON m.job_id = h.job_id JOIN jobs j ON j.id = m.into_id
			WHERE `+ofEmployer+` AND h.to_state IN `+triedStates+`
		ORDER BY 1, 2`, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	seen := map[int64]map[string]bool{}
	for rows.Next() {
		var id int64
		var st string
		if err := rows.Scan(&id, &st); err != nil {
			return nil, err
		}
		if st == "" {
			continue
		}
		if seen[id] == nil {
			seen[id] = map[string]bool{}
		}
		if !seen[id][st] {
			seen[id][st] = true
			out[id] = append(out[id], st)
		}
	}
	return out, rows.Err()
}

// CompanyTransitions returns the most recent user-state changes of a
// company's jobs, newest first. A zero limit defaults to 12 and the result is
// capped at 50.
func (s *Store) CompanyTransitions(ctx context.Context, slug string, limit int) ([]CompanyTransitionRow, error) {
	if limit <= 0 {
		limit = 12
	}
	if limit > 50 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT h.job_id, j.title, h.from_state, h.to_state, h.at
		FROM job_state_history h JOIN jobs j ON j.id = h.job_id
		WHERE `+ofEmployer+` AND j.id NOT IN (SELECT job_id FROM job_merges)
		ORDER BY h.at DESC, h.id DESC LIMIT ?2`, slug, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CompanyTransitionRow{}
	for rows.Next() {
		var r CompanyTransitionRow
		if err := rows.Scan(&r.JobID, &r.JobTitle, &r.From, &r.To, &r.At); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- company notes ---------------------------------------------------

// CompanyNotesWithTime returns the user's notes about a company and when they
// were last saved ("" for both when none).
func (s *Store) CompanyNotesWithTime(ctx context.Context, slug string) (string, string, error) {
	var n, at string
	err := s.db.QueryRowContext(ctx, `SELECT notes, updated_at FROM company_notes WHERE company_slug = ?`, slug).Scan(&n, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return n, at, err
}

// CompanyNotes returns the user's notes about a company ("" when none).
func (s *Store) CompanyNotes(ctx context.Context, slug string) (string, error) {
	n, _, err := s.CompanyNotesWithTime(ctx, slug)
	return n, err
}

// MergedNotes returns the notes on the employers of the copies merged into a job, where
// they are spelled differently: "Acme: ...", one per line. A note on a source that hides
// the employer is not about this one.
func (s *Store) MergedNotes(ctx context.Context, jobID int64) (string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT job_id FROM job_merges WHERE into_id = ? ORDER BY job_id`, jobID)
	if err != nil {
		return "", err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return "", err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return "", err
	}
	kept, err := s.GetJob(ctx, jobID)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{s.EmployerKey(ctx, kept): true}
	var out []string
	for _, id := range ids {
		j, err := s.GetJob(ctx, id)
		if err != nil {
			return "", err
		}
		key := s.EmployerKey(ctx, j)
		if seen[key] || strings.HasPrefix(key, jobKey) {
			continue
		}
		seen[key] = true
		notes, err := s.CompanyNotes(ctx, key)
		if err != nil {
			return "", err
		}
		if notes != "" {
			out = append(out, j.Company+": "+notes)
		}
	}
	return strings.Join(out, "\n"), nil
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
