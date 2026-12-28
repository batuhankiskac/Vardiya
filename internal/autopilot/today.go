package autopilot

import (
	"context"
	"encoding/json"
	"time"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// MatchItem is one high-match job on "Bugün" or in the digest.
type MatchItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Company     string `json:"company"`
	City        string `json:"city"`
	Source      string `json:"source"`
	URL         string `json:"url"`
	Score       int    `json:"score"`
	Verdict     string `json:"verdict"`
	FirstSeenAt string `json:"firstSeenAt"`
	Deadline    string `json:"deadline"`
	State       string `json:"state"`
	Fresh       bool   `json:"fresh"` // first seen within the last 24 hours
}

// SourceCount is the number of new jobs one source brought.
type SourceCount struct {
	Source string `json:"source"`
	Count  int    `json:"count"`
}

// ClosedItem is a tracked job whose posting closed.
type ClosedItem struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Company string `json:"company"`
	State   string `json:"state"`
}

// Since is the "dünden beri" summary.
type Since struct {
	NewJobs     int           `json:"newJobs"`
	BySource    []SourceCount `json:"bySource"`
	ClosedSaved []ClosedItem  `json:"closedSaved"`
}

// ProgramItem is one talent program opening soon.
//
// EXTENSION POINT: the talent-program calendar lives on another branch. When
// it lands, fill Today.Programs from its service and set ProgramsAvailable;
// until then the screen shows a labelled placeholder and never invented data.
type ProgramItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Company   string `json:"company"`
	OpensAt   string `json:"opensAt"`
	URL       string `json:"url"`
	Deadlines string `json:"deadline"`
}

// LocalItem is one job suggested by its approximate fit.
type LocalItem struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	Company     string   `json:"company"`
	City        string   `json:"city"`
	Source      string   `json:"source"`
	Score       int      `json:"score"`
	Skills      []string `json:"skills"` // profile skills the posting mentions
	FirstSeenAt string   `json:"firstSeenAt"`
	Fresh       bool     `json:"fresh"` // first seen within the last day
	Deadline    string   `json:"deadline"`
	State       string   `json:"state"`
}

// Today is everything the "Bugün" screen shows.
type Today struct {
	GeneratedAt string               `json:"generatedAt"`
	Threshold   int                  `json:"threshold"`
	Matches     []MatchItem          `json:"matches"`
	MatchTotal  int                  `json:"matchTotal"` // all of them; Matches holds the best matchLimit
	Deadlines   model.DeadlineGroups `json:"deadlines"`  // overdue, today, next 7 days; "later" is left empty
	// ProgramsAvailable is false until the programs lane is merged (see ProgramItem).
	ProgramsAvailable bool          `json:"programsAvailable"`
	Programs          []ProgramItem `json:"programs"`
	Autopilot         Status        `json:"autopilot"`
	Since             Since         `json:"since"`
	// Unscored counts open, untriaged jobs never matched; UnscoredEligible is
	// how many of them pass the hard filters (at most
	// contract.MaxJobBatch are counted). HasProfile false means matching cannot start yet.
	Unscored         int  `json:"unscored"`
	UnscoredEligible int  `json:"unscoredEligible"`
	HasProfile       bool `json:"hasProfile"`
	// ProfileUnreadable: profile.yaml is damaged, which is not the same as empty.
	ProfileUnreadable bool `json:"profileUnreadable"`
	// LocalMatches are the best unscored jobs by their approximate fit
	// (match.LocalFit), LocalTotal how many reach the threshold. Without a
	// provider they are the only suggestions the screen has.
	LocalMatches []LocalItem `json:"localMatches"`
	LocalTotal   int         `json:"localTotal"`
	// StudentMode mirrors profile.StudentMode: the UI shows student-only rows
	// (talent programs) only when it is true. False without a profile.
	StudentMode bool `json:"studentMode"`
}

const (
	matchWindow = 7 * 24 * time.Hour // how far back "new" high matches are still shown
	matchLimit  = 12
	sinceWindow = 24 * time.Hour
)

// effectiveDeadline is the deadline the user has set, else that of the posting.
const effectiveDeadline = `COALESCE(NULLIF((SELECT t.deadline_at FROM job_tracking t WHERE t.job_id = jobs.id), ''), jobs.deadline_at)`

// tooLate reports a deadline that has passed; an unknown one has not.
func tooLate(deadline string, now time.Time) bool {
	t := model.ParseTime(deadline)
	return !t.IsZero() && model.DeadlineEnd(t, now.Location()).Before(now)
}

// countTopMatches counts the untriaged jobs TopMatches lists without a limit.
func countTopMatches(ctx context.Context, st *store.Store, since string, threshold int, now time.Time) (n int, err error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT `+effectiveDeadline+` FROM jobs WHERE `+topMatchWhere(true), threshold, since)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var deadline string
		if err := rows.Scan(&deadline); err != nil {
			return 0, err
		}
		if !tooLate(deadline, now) {
			n++
		}
	}
	return n, rows.Err()
}

// topMatchWhere selects the jobs of TopMatches; its arguments are the threshold and since.
func topMatchWhere(onlyNew bool) string {
	w := `match_status = '` + model.MatchRanked + `' AND match_score >= ? AND closed = 0 AND first_seen_at >= ? AND id NOT IN (SELECT job_id FROM job_merges) AND `
	if onlyNew {
		return w + `user_state = '` + string(model.StateNew) + `'`
	}
	return w + `user_state <> '` + string(model.StateHidden) + `'`
}

// TopMatches returns ranked jobs at or above threshold first seen since the
// given time, best first. onlyNew limits it to untriaged jobs; otherwise every
// state but hidden counts (the digest also lists what the user already saved).
// A job not applied to whose deadline has passed is left out.
func TopMatches(ctx context.Context, st *store.Store, since string, threshold, limit int, onlyNew bool, now time.Time) ([]MatchItem, error) {
	q := `SELECT id, title, company, city, source, url, match_score, COALESCE(match_reasons, ''), first_seen_at,
		` + effectiveDeadline + `, user_state
		FROM jobs WHERE ` + topMatchWhere(onlyNew)
	q += ` ORDER BY match_score DESC, id`
	rows, err := st.DB().QueryContext(ctx, q, threshold, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MatchItem{}
	fresh := model.FormatTime(now.Add(-sinceWindow))
	for len(out) < limit && rows.Next() {
		var m MatchItem
		var score float64
		var reasons string
		if err := rows.Scan(&m.ID, &m.Title, &m.Company, &m.City, &m.Source, &m.URL, &score, &reasons, &m.FirstSeenAt, &m.Deadline, &m.State); err != nil {
			return nil, err
		}
		if s := model.UserState(m.State); (s == model.StateNew || s == model.StateSaved || s == model.StatePreparing) && tooLate(m.Deadline, now) {
			continue
		}
		m.Score = int(score + 0.5)
		m.Fresh = m.FirstSeenAt >= fresh
		var mr model.MatchReasons
		if json.Unmarshal([]byte(reasons), &mr) == nil {
			m.Verdict = mr.Verdict
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SinceYesterday summarises the last 24 hours: new jobs per source and tracked
// postings that closed. There is no "closed at" column, so a posting counts as
// recently closed when it was last seen within the last three days.
func SinceYesterday(ctx context.Context, st *store.Store, now time.Time) (Since, error) {
	s := Since{BySource: []SourceCount{}, ClosedSaved: []ClosedItem{}}
	rows, err := st.DB().QueryContext(ctx, `SELECT source, COUNT(*) FROM jobs WHERE first_seen_at >= ? AND id NOT IN (SELECT job_id FROM job_merges) GROUP BY source ORDER BY COUNT(*) DESC, source`,
		model.FormatTime(now.Add(-sinceWindow)))
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var c SourceCount
		if err := rows.Scan(&c.Source, &c.Count); err != nil {
			rows.Close()
			return s, err
		}
		s.BySource = append(s.BySource, c)
		s.NewJobs += c.Count
	}
	rows.Close()
	crows, err := st.DB().QueryContext(ctx, `SELECT id, title, company, user_state FROM jobs
		WHERE closed = 1 AND user_state IN ('`+string(model.StateSaved)+`','`+string(model.StatePreparing)+`') AND closed_at >= ? AND id NOT IN (SELECT job_id FROM job_merges) ORDER BY closed_at DESC LIMIT 20`,
		model.FormatTime(now.Add(-3*24*time.Hour)))
	if err != nil {
		return s, err
	}
	defer crows.Close()
	for crows.Next() {
		var c ClosedItem
		if err := crows.Scan(&c.ID, &c.Title, &c.Company, &c.State); err != nil {
			return s, err
		}
		s.ClosedSaved = append(s.ClosedSaved, c)
	}
	return s, crows.Err()
}

// DueSoon returns overdue, today and next-7-day deadlines and next actions.
func DueSoon(ctx context.Context, st *store.Store, now time.Time) (model.DeadlineGroups, error) {
	jobs, err := st.ListTracked(ctx)
	if err != nil {
		return model.DeadlineGroups{}, err
	}
	g := tracker.Group(tracker.Items(jobs), now)
	g.Later = []model.DeadlineItem{}
	return g, nil
}

// BuildToday assembles the screen. status comes from Runner.Status.
func BuildToday(ctx context.Context, st *store.Store, prof *profile.Profile, status Status, now time.Time) (Today, error) {
	t := Today{GeneratedAt: model.FormatTime(now), Threshold: status.Threshold, Autopilot: status, Programs: []ProgramItem{}, LocalMatches: []LocalItem{}}
	var err error
	since := model.FormatTime(now.Add(-matchWindow))
	if t.Matches, err = TopMatches(ctx, st, since, status.Threshold, matchLimit, true, now); err != nil {
		return t, err
	}
	if t.MatchTotal, err = countTopMatches(ctx, st, since, status.Threshold, now); err != nil {
		return t, err
	}
	if t.Deadlines, err = DueSoon(ctx, st, now); err != nil {
		return t, err
	}
	if t.Since, err = SinceYesterday(ctx, st, now); err != nil {
		return t, err
	}
	var local []match.LocalMatch
	t.Unscored, t.UnscoredEligible, local, err = match.Unscored(ctx, st, prof, status.Threshold, status.NoProvider, now)
	fresh := model.FormatTime(now.Add(-sinceWindow))
	for _, m := range local {
		if m.Job.FirstSeenAt < since {
			continue
		}
		t.LocalTotal++
		if len(t.LocalMatches) < matchLimit {
			t.LocalMatches = append(t.LocalMatches, LocalItem{ID: m.Job.ID, Title: m.Job.Title, Company: m.Job.Company, City: m.Job.City,
				Source: string(m.Job.Source), Score: m.Score, Skills: m.Skills, FirstSeenAt: m.Job.FirstSeenAt, Fresh: m.Job.FirstSeenAt >= fresh,
				Deadline: m.Job.DeadlineAt, State: string(m.Job.UserState)})
		}
	}
	t.HasProfile = prof != nil && !prof.Empty()
	t.StudentMode = t.HasProfile && prof.StudentMode(now)
	return t, err
}
