package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// trackerStates are the states shown on the tracker board (hidden and new are not).
var trackerStates = []model.UserState{
	model.StateSaved, model.StatePreparing, model.StateApplied, model.StateInterview, model.StateOffer, model.StateRejected,
}

// sqlStates is the inside of an SQL IN (...) list of states.
func sqlStates(states []model.UserState) string {
	q := make([]string, len(states))
	for i, s := range states {
		q[i] = "'" + string(s) + "'"
	}
	return strings.Join(q, ",")
}

func now() string { return model.FormatTime(time.Now()) }

// setStateTx changes jobs.user_state and appends a history row when the state
// actually changed. Every state change in the app goes through SetUserState,
// so the history is complete for jobs touched after the tracker shipped.
func (s *Store) setStateTx(ctx context.Context, id int64, state model.UserState, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old string
	if err := tx.QueryRowContext(ctx, `SELECT user_state FROM jobs WHERE id = ?`, id).Scan(&old); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if old == string(state) {
		return nil
	}
	if old == string(model.StateHidden) { // the job goes on from where it was hidden
		before, err := dropHiding(ctx, tx, id)
		if err != nil {
			return err
		}
		if before != "" {
			old = string(before)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET user_state = ? WHERE id = ?`, string(state), id); err != nil {
		return err
	}
	if old == string(state) {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO job_state_history(job_id, from_state, to_state, at) VALUES (?, ?, ?, ?)`,
		id, old, string(state), model.FormatTime(at)); err != nil {
		return err
	}
	return tx.Commit()
}

// dropHiding takes the hiding of a hidden job out of its history, which then does
// not show a second application or answer. Returns the state before ("" = the
// history does not say).
func dropHiding(ctx context.Context, tx *sql.Tx, id int64) (model.UserState, error) {
	var row int64
	var from, to model.UserState
	err := tx.QueryRowContext(ctx, `SELECT id, from_state, to_state FROM job_state_history WHERE job_id = ? ORDER BY id DESC LIMIT 1`, id).Scan(&row, &from, &to)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || to != model.StateHidden || from == model.StateHidden || !model.ValidUserState(from) {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM job_state_history WHERE id = ?`, row)
	return from, err
}

// Unhide takes the hiding of a job back: it has the state it had before ("new"
// when that is not known). Returns that state.
func (s *Store) Unhide(ctx context.Context, id int64) (model.UserState, error) {
	var state, before model.UserState
	err := s.db.QueryRowContext(ctx, `SELECT user_state, COALESCE((SELECT CASE WHEN to_state = 'hidden' THEN from_state END
		FROM job_state_history WHERE job_id = jobs.id ORDER BY id DESC LIMIT 1), '') FROM jobs WHERE id = ?`, id).Scan(&state, &before)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil || state != model.StateHidden {
		return state, err
	}
	if before == model.StateHidden || !model.ValidUserState(before) {
		before = model.StateNew
	}
	return before, s.SetUserState(ctx, id, before)
}

// StateHistory returns a job's state changes, oldest first.
func (s *Store) StateHistory(ctx context.Context, id int64) ([]model.StateChange, error) {
	return queryStateHistory(ctx, s.db, id)
}

// queryStateHistory is StateHistory on an arbitrary querier, so callers that
// hold a transaction can read the history inside it.
func queryStateHistory(ctx context.Context, q querier, id int64) ([]model.StateChange, error) {
	rows, err := q.QueryContext(ctx, `SELECT from_state, to_state, at FROM job_state_history WHERE job_id = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.StateChange{}
	for rows.Next() {
		var c model.StateChange
		if err := rows.Scan(&c.From, &c.To, &c.At); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetTracking returns the tracking data of one job (zero values when none saved).
func (s *Store) GetTracking(ctx context.Context, id int64) (model.TrackingInfo, error) {
	t := model.TrackingInfo{JobID: id}
	// The tracking row and the state history must come from one snapshot, so
	// both reads run in a single short transaction. Nothing else may touch the
	// database while it is open: the pool has only one connection.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return t, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT j.user_state, j.notes, j.deadline_at,
		COALESCE(t.next_action, ''), COALESCE(t.next_action_at, ''), COALESCE(t.contact, ''), COALESCE(t.deadline_at, '')
		FROM jobs j LEFT JOIN job_tracking t ON t.job_id = j.id WHERE j.id = ?`, id).Scan(
		&t.State, &t.Notes, &t.ExtractedDeadline, &t.NextAction, &t.NextActionAt, &t.Contact, &t.DeadlineAt)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	hist, err := queryStateHistory(ctx, tx, id)
	if err != nil {
		return t, err
	}
	if err := tx.Commit(); err != nil {
		return t, err
	}
	t.EffectiveDeadline = t.DeadlineAt
	if t.EffectiveDeadline == "" {
		t.EffectiveDeadline = t.ExtractedDeadline
	}
	t.History = hist
	return t, nil
}

// SaveTracking stores notes (jobs.notes) and the tracking row. Time fields must
// be TimeFormat strings or empty.
func (s *Store) SaveTracking(ctx context.Context, id int64, u model.TrackingUpdate) error {
	for _, v := range []string{u.NextActionAt, u.DeadlineAt} {
		if v != "" && model.ParseTime(v).IsZero() {
			return fmt.Errorf("invalid time %q", v)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `UPDATE jobs SET notes = ? WHERE id = ?`, u.Notes, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	var deadline string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT deadline_at FROM job_tracking WHERE job_id = ?), '')`, id).Scan(&deadline); err != nil {
		return err
	}
	if deadline != u.DeadlineAt {
		if err := rejudge(ctx, tx, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO job_tracking(job_id, next_action, next_action_at, contact, deadline_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(job_id) DO UPDATE SET next_action = excluded.next_action, next_action_at = excluded.next_action_at,
			contact = excluded.contact, deadline_at = excluded.deadline_at, updated_at = excluded.updated_at`,
		id, strings.TrimSpace(u.NextAction), u.NextActionAt, strings.TrimSpace(u.Contact), u.DeadlineAt, now()); err != nil {
		return err
	}
	return tx.Commit()
}

// ListTracked returns jobs on the tracker board plus "new" jobs that carry a
// user deadline or next action (so they show up under "Son tarihler").
func (s *Store) ListTracked(ctx context.Context) ([]model.TrackedJob, error) {
	in := make([]string, len(trackerStates))
	args := make([]any, len(trackerStates))
	for i, st := range trackerStates {
		in[i], args[i] = "?", string(st)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.title, j.company, j.city, `+liveAddress("url")+`, j.user_state, j.closed,
		CASE WHEN j.match_status = 'ranked' THEN CAST(ROUND(COALESCE(j.match_score, -1)) AS INTEGER) ELSE -1 END,
		COALESCE(NULLIF(t.deadline_at, ''), j.deadline_at), COALESCE(t.next_action, ''), COALESCE(t.next_action_at, ''),
		COALESCE(t.contact, ''), j.notes <> '',
		COALESCE((SELECT MAX(h.at) FROM job_state_history h WHERE h.job_id = j.id AND `+realApplication+`), ''),
		COALESCE((SELECT MAX(at) FROM job_state_history h WHERE h.job_id = j.id), j.first_seen_at)
		FROM jobs j LEFT JOIN job_tracking t ON t.job_id = j.id
		WHERE (j.user_state IN (`+strings.Join(in, ",")+`)
		   OR (j.user_state = 'new' AND (COALESCE(t.deadline_at, '') <> '' OR COALESCE(t.next_action_at, '') <> '')))
		   AND j.id NOT IN (SELECT job_id FROM job_merges)
		ORDER BY j.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.TrackedJob{}
	for rows.Next() {
		var t model.TrackedJob
		var st string
		var closed int
		if err := rows.Scan(&t.ID, &t.Title, &t.Company, &t.City, &t.URL, &st, &closed, &t.MatchScore,
			&t.Deadline, &t.NextAction, &t.NextActionAt, &t.Contact, &t.HasNotes, &t.AppliedAt, &t.StateChangedAt); err != nil {
			return nil, err
		}
		t.State, t.Closed = model.UserState(st), closed == 1
		out = append(out, t)
	}
	return out, rows.Err()
}

// Conditions on a job_state_history row h of a job j that still stands. The
// weekly numbers and the lists of the digest share them.
var (
	// realApplication: the user applied. Coming back to "applied" from an
	// answer set by mistake is no new application.
	realApplication = `(h.to_state = 'applied' AND (h.from_state NOT IN (` + sqlStates(model.AnsweredStates) + `)
			OR NOT EXISTS (SELECT 1 FROM job_state_history e WHERE e.job_id = h.job_id AND e.id < h.id AND e.to_state = 'applied')))`
	// StandingApplication: the user applied and has not taken it back.
	StandingApplication = `(` + realApplication + ` AND j.user_state IN (` + sqlStates(model.AppliedStates) + `))`
	// StandingAnswer: an answer of the employer that was not taken back. A later
	// step back to waiting takes it back (hiding the job does not), and so does
	// one from an offer or a rejection to an earlier answer; that step itself is
	// no new interview, unless the one before had been taken back.
	StandingAnswer = `(h.to_state IN (` + sqlStates(model.AnsweredStates) + `)
		AND NOT EXISTS (SELECT 1 FROM job_state_history e WHERE e.job_id = h.job_id AND e.id > h.id
			AND (e.to_state IN ('applied', 'preparing', 'saved', 'new')
				OR h.to_state = 'offer' AND e.to_state = 'interview' OR h.to_state = 'rejected' AND e.to_state IN ('interview', 'offer')))
		AND NOT (h.to_state = 'interview' AND h.from_state IN ('offer', 'rejected')
			AND EXISTS (SELECT 1 FROM job_state_history e WHERE e.job_id = h.job_id AND e.id < h.id AND e.to_state = 'interview'
				AND NOT EXISTS (SELECT 1 FROM job_state_history b WHERE b.job_id = h.job_id AND b.id > e.id AND b.id < h.id
					AND b.to_state IN ('applied', 'preparing', 'saved', 'new')))))`
	// StandingResponse: such an answer to an application. A refusal after an
	// offer is mostly the applicant's own.
	StandingResponse = `(` + StandingAnswer + ` AND h.from_state IN (` + sqlStates(model.AppliedStates) + `) AND NOT (h.from_state = 'offer' AND h.to_state = 'rejected'))`
)

// WeeklySummary counts distinct jobs that moved into the given states at or
// after since (a TimeFormat string). An application that was later undone —
// the job is back in a pre-applied state (new/saved/hidden/preparing) — is
// not counted in Applied: the weekly number reflects applications that still
// stand. History rows are kept, and the funnel/insights "ever applied" counts
// that read job_state_history directly are deliberately unaffected.
func (s *Store) WeeklySummary(ctx context.Context, since string) (model.WeeklySummary, error) {
	w := model.WeeklySummary{Since: since}
	err := s.db.QueryRowContext(ctx, `SELECT
		COUNT(DISTINCT CASE WHEN `+StandingApplication+` THEN h.job_id END),
		COUNT(DISTINCT CASE WHEN `+StandingResponse+` THEN h.job_id END),
		COUNT(DISTINCT CASE WHEN h.to_state = 'interview' AND `+StandingAnswer+` THEN h.job_id END),
		COUNT(DISTINCT CASE WHEN h.to_state = 'offer' AND `+StandingAnswer+` THEN h.job_id END)
		FROM job_state_history h JOIN jobs j ON j.id = h.job_id
		WHERE h.at >= ?`, since).Scan(&w.Applied, &w.Responses, &w.Interviews, &w.Offers)
	return w, err
}

// Notified reports whether a notification key was already shown.
func (s *Store) Notified(ctx context.Context, key string) (bool, error) {
	s.notifiedMu.Lock()
	at, shown := s.shown[key]
	s.notifiedMu.Unlock()
	if shown {
		return true, s.MarkNotified(ctx, key, at)
	}
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notified WHERE key = ?`, key).Scan(&n)
	return n > 0, err
}

// MarkNotified records a notification as shown (idempotent) and drops records
// older than 60 days so the table stays small. A follow-up and the notices of a
// program stay due for longer and would be announced again.
func (s *Store) MarkNotified(ctx context.Context, key string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO notified(key, at) VALUES (?, ?)`, key, model.FormatTime(at)); err != nil {
		// It was shown: showing it again every minute until the disk has room or
		// another program lets go of the database would be worse than a lost record.
		slog.Warn("notification not recorded", "key", key, "err", err)
		s.notifiedMu.Lock()
		if s.shown == nil {
			s.shown = map[string]time.Time{}
		}
		s.shown[key] = at
		s.notifiedMu.Unlock()
		return nil
	}
	s.notifiedMu.Lock()
	delete(s.shown, key)
	s.notifiedMu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM notified WHERE at < ? AND key NOT LIKE '`+model.NoticeFollowUpPrefix+`%' AND key NOT LIKE '`+model.NoticeProgramOpenPrefix+`%' AND key NOT LIKE '`+model.NoticeProgramLeadPrefix+`%'`, model.FormatTime(at.AddDate(0, 0, -60)))
	return err
}
