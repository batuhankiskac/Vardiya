package programs

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Repo persists programs, their windows and the user's tracking in the app
// database (tables created by migration 0701).
type Repo struct {
	DB *sql.DB
}

// ErrNotFound is returned for an unknown program id.
var ErrNotFound = i18n.NewError("programs.programNotFound")

func joinClasses(cs []int) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = strconv.Itoa(c)
	}
	return strings.Join(parts, ",")
}

func splitClasses(s string) []int {
	out := []int{}
	for _, f := range strings.Split(s, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func splitDepts(s string) []string {
	out := []string{}
	for _, f := range strings.Split(s, "|") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// SyncSeed upserts the embedded seed by key. Existing rows keep their id (so
// tracking survives); their descriptive fields and seed windows are
// refreshed. User-entered windows (source "user") are never touched.
func (r *Repo) SyncSeed(ctx context.Context, seed []Program, now time.Time) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range seed {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO programs(key, company, name, type, classes, new_grad_ok, min_gpa, departments, location, start_month, end_month, url, source, notes, created_at)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(key) DO UPDATE SET company=excluded.company, name=excluded.name, type=excluded.type, classes=excluded.classes,
  new_grad_ok=excluded.new_grad_ok, min_gpa=excluded.min_gpa, departments=excluded.departments, location=excluded.location,
  start_month=excluded.start_month, end_month=excluded.end_month, url=excluded.url, notes=excluded.notes
WHERE programs.source = 'seed'`,
			p.Key, p.Company, p.Name, string(p.Type), joinClasses(p.Classes), boolInt(p.NewGradOK), p.MinGPA,
			strings.Join(p.Departments, "|"), p.Location, p.StartMonth, p.EndMonth, p.URL, SourceSeed, p.Notes, model.FormatTime(now)); err != nil {
			return fmt.Errorf("seed %s: %w", p.Key, err)
		}
		var id int64
		var src string
		if err := tx.QueryRowContext(ctx, `SELECT id, source FROM programs WHERE key = ?`, p.Key).Scan(&id, &src); err != nil {
			return err
		}
		if src != SourceSeed {
			continue // the user took this key over; leave it alone
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM program_windows WHERE program_id = ? AND source <> 'user'`, id); err != nil {
			return err
		}
		for _, w := range p.Windows {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO program_windows(program_id, year, open_date, close_date, confidence, source) VALUES (?,?,?,?,?,?)`,
				id, w.Year, w.Open, w.Close, string(w.Confidence), w.Source); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Add inserts a user or Youthall program. A key that already exists returns
// the existing id unchanged, so adding the same page twice is harmless.
func (r *Repo) Add(ctx context.Context, p Program, now time.Time) (int64, error) {
	if p.Key == "" || p.Company == "" || p.Name == "" || !ValidType(p.Type) {
		return 0, i18n.NewError("programs.companyProgramNameAndType")
	}
	if p.Source == SourceYouthall { // the shipped list has some of these pages
		if id, err := r.byPage(ctx, p.URL); err != nil || id != 0 {
			return id, err
		}
	}
	if _, err := r.DB.ExecContext(ctx, `
INSERT OR IGNORE INTO programs(key, company, name, type, classes, new_grad_ok, min_gpa, departments, location, start_month, end_month, url, source, notes, created_at)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.Key, p.Company, p.Name, string(p.Type), joinClasses(p.Classes), boolInt(p.NewGradOK), p.MinGPA,
		strings.Join(p.Departments, "|"), p.Location, p.StartMonth, p.EndMonth, p.URL, p.Source, p.Notes, model.FormatTime(now)); err != nil {
		return 0, err
	}
	var id int64
	err := r.DB.QueryRowContext(ctx, `SELECT id FROM programs WHERE key = ?`, p.Key).Scan(&id)
	return id, err
}

// byPage finds the program whose page has this address (0 = none).
func (r *Repo) byPage(ctx context.Context, page string) (int64, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id, url FROM programs WHERE url <> '' ORDER BY id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var u string
		if err := rows.Scan(&id, &u); err != nil {
			return 0, err
		}
		if pageKey(u) == pageKey(page) {
			return id, nil
		}
	}
	return 0, rows.Err()
}

func pageKey(u string) string {
	u, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(u)), "#")
	u, _, _ = strings.Cut(u, "?")
	_, u, _ = strings.Cut(u, "://")
	return strings.TrimSuffix(strings.TrimPrefix(u, "www."), "/")
}

// Delete removes a user or Youthall program (seed rows are managed by the
// seed file and cannot be deleted).
func (r *Repo) Delete(ctx context.Context, id int64) error {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM programs WHERE id = ? AND source <> 'seed'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return i18n.NewError("programs.onlyProgramsYouAddedYourself")
	}
	return nil
}

// List returns every program with its windows, ordered by company and name.
func (r *Repo) List(ctx context.Context) ([]Program, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id, key, company, name, type, classes, new_grad_ok, min_gpa, departments, location, start_month, end_month, url, source, notes FROM programs ORDER BY company COLLATE NOCASE, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Program{}
	byID := map[int64]int{}
	for rows.Next() {
		var p Program
		var typ, classes, depts string
		var ng int
		if err := rows.Scan(&p.ID, &p.Key, &p.Company, &p.Name, &typ, &classes, &ng, &p.MinGPA, &depts, &p.Location, &p.StartMonth, &p.EndMonth, &p.URL, &p.Source, &p.Notes); err != nil {
			return nil, err
		}
		p.Type, p.Classes, p.NewGradOK, p.Departments, p.Windows = Type(typ), splitClasses(classes), ng != 0, splitDepts(depts), []Window{}
		byID[p.ID] = len(out)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	wr, err := r.DB.QueryContext(ctx, `SELECT program_id, year, open_date, close_date, confidence, source FROM program_windows ORDER BY year`)
	if err != nil {
		return nil, err
	}
	defer wr.Close()
	for wr.Next() {
		var id int64
		var w Window
		var conf string
		if err := wr.Scan(&id, &w.Year, &w.Open, &w.Close, &conf, &w.Source); err != nil {
			return nil, err
		}
		w.Confidence = Confidence(conf)
		if i, ok := byID[id]; ok {
			out[i].Windows = append(out[i].Windows, w)
		}
	}
	return out, wr.Err()
}

// Get returns one program.
func (r *Repo) Get(ctx context.Context, id int64) (Program, error) {
	all, err := r.List(ctx)
	if err != nil {
		return Program{}, err
	}
	for _, p := range all {
		if p.ID == id {
			return p, nil
		}
	}
	return Program{}, ErrNotFound
}

// SetWindow stores a window the user states (verified) for a year.
func (r *Repo) SetWindow(ctx context.Context, id int64, w Window) error {
	if w.Year < 2000 || w.Year > 2100 {
		return i18n.NewError("programs.invalidYear")
	}
	for _, d := range []string{w.Open, w.Close} {
		if d != "" && parseDate(d, time.UTC).IsZero() {
			return i18n.NewError("programs.invalidDateYyyyMmDd", d)
		}
	}
	if w.Open != "" && w.Close != "" && w.Close < w.Open {
		return i18n.NewError("programs.theDeadlineCannotBeBefore")
	}
	if w.Open == "" && w.Close == "" {
		_, err := r.DB.ExecContext(ctx, `DELETE FROM program_windows WHERE program_id = ? AND year = ?`, id, w.Year)
		return err
	}
	_, err := r.DB.ExecContext(ctx, `
INSERT INTO program_windows(program_id, year, open_date, close_date, confidence, source) VALUES (?,?,?,?, 'verified', 'user')
ON CONFLICT(program_id, year) DO UPDATE SET open_date=excluded.open_date, close_date=excluded.close_date, confidence='verified', source='user'`,
		id, w.Year, w.Open, w.Close)
	return err
}

// Trackings returns the tracking rows by program id.
func (r *Repo) Trackings(ctx context.Context) (map[int64]Tracking, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT program_id, lead_days, status, apply_url, checked_at, changed_at, seen_at FROM program_tracking`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Tracking{}
	for rows.Next() {
		var id int64
		t := Tracking{Tracked: true}
		if err := rows.Scan(&id, &t.LeadDays, &t.Status, &t.ApplyURL, &t.CheckedAt, &t.ChangedAt, &t.SeenAt); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

// Track starts (or re-configures) tracking with the given lead days.
func (r *Repo) Track(ctx context.Context, id int64, leadDays int, now time.Time) error {
	if leadDays <= 0 {
		leadDays = DefaultLeadDays
	}
	if leadDays > 120 {
		leadDays = 120
	}
	if _, err := r.Get(ctx, id); err != nil {
		return err
	}
	_, err := r.DB.ExecContext(ctx, `
INSERT INTO program_tracking(program_id, lead_days, tracked_at) VALUES (?,?,?)
ON CONFLICT(program_id) DO UPDATE SET lead_days = excluded.lead_days`, id, leadDays, model.FormatTime(now))
	return err
}

// Untrack stops tracking.
func (r *Repo) Untrack(ctx context.Context, id int64) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM program_tracking WHERE program_id = ?`, id)
	return err
}

// RecordCheck stores the result of an open-check. changed marks a status flip
// (changed_at is only rewritten then), seen that the page offers to apply now.
func (r *Repo) RecordCheck(ctx context.Context, id int64, status, applyURL string, changed, seen bool, now time.Time) error {
	at := model.FormatTime(now)
	q := `UPDATE program_tracking SET status = ?, apply_url = ?, checked_at = ? WHERE program_id = ?`
	args := []any{status, applyURL, at, id}
	if changed {
		q = `UPDATE program_tracking SET status = ?, apply_url = ?, checked_at = ?, changed_at = ? WHERE program_id = ?`
		args = []any{status, applyURL, at, at, id}
	}
	if seen {
		q = strings.Replace(q, " WHERE", ", seen_at = ? WHERE", 1)
		args = slices.Insert(args, len(args)-1, any(at))
	}
	_, err := r.DB.ExecContext(ctx, q, args...)
	return err
}

// TrackedPrograms returns tracked programs with their tracking state.
func (r *Repo) TrackedPrograms(ctx context.Context) ([]Tracked, error) {
	ps, err := r.List(ctx)
	if err != nil {
		return nil, err
	}
	tr, err := r.Trackings(ctx)
	if err != nil {
		return nil, err
	}
	var out []Tracked
	for _, p := range ps {
		if t, ok := tr[p.ID]; ok {
			out = append(out, Tracked{Program: p, Tracking: t})
		}
	}
	return out, nil
}
