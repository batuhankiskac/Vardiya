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
	// how many of them pass the hard filters (checked on the newest
	// contract.MaxJobBatch). HasProfile false means matching cannot start yet.
	Unscored         int  `json:"unscored"`
	UnscoredEligible int  `json:"unscoredEligible"`
	HasProfile       bool `json:"hasProfile"`
	// StudentMode mirrors profile.StudentMode: the UI shows student-only rows
	// (talent programs) only when it is true. False without a profile.
	StudentMode bool `json:"studentMode"`
}

const (
	matchWindow = 7 * 24 * time.Hour // how far back "new" high matches are still shown
	matchLimit  = 12
	sinceWindow = 24 * time.Hour
)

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
func TopMatches(ctx context.Context, st *store.Store, since string, threshold, limit int, onlyNew bool, now time.Time) ([]MatchItem, error) {
	q := `SELECT id, title, company, city, source, url, match_score, COALESCE(match_reasons, ''), first_seen_at,
		COALESCE(NULLIF((SELECT t.deadline_at FROM job_tracking t WHERE t.job_id = jobs.id), ''), jobs.deadline_at), user_state
		FROM jobs WHERE ` + topMatchWhere(onlyNew)
	q += ` ORDER BY match_score DESC, id LIMIT ?`
	rows, err := st.DB().QueryContext(ctx, q, threshold, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MatchItem{}
	fresh := model.FormatTime(now.Add(-sinceWindow))
	for rows.Next() {
		var m MatchItem
		var score float64
		var reasons string
		if err := rows.Scan(&m.ID, &m.Title, &m.Company, &m.City, &m.Source, &m.URL, &score, &reasons, &m.FirstSeenAt, &m.Deadline, &m.State); err != nil {
			return nil, err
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
		WHERE closed = 1 AND user_state IN ('`+string(model.StateSaved)+`','`+string(model.StatePreparing)+`') AND last_seen_at >= ? AND id NOT IN (SELECT job_id FROM job_merges) ORDER BY last_seen_at DESC LIMIT 20`,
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
	t := Today{GeneratedAt: model.FormatTime(now), Threshold: status.Threshold, Autopilot: status, Programs: []ProgramItem{}}
	var err error
	since := model.FormatTime(now.Add(-matchWindow))
	if t.Matches, err = TopMatches(ctx, st, since, status.Threshold, matchLimit, true, now); err != nil {
		return t, err
	}
	if err = st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE `+topMatchWhere(true), status.Threshold, since).Scan(&t.MatchTotal); err != nil {
		return t, err
	}
	if t.Deadlines, err = DueSoon(ctx, st, now); err != nil {
		return t, err
	}
	if t.Since, err = SinceYesterday(ctx, st, now); err != nil {
		return t, err
	}
	var eligible []int64
	t.Unscored, eligible, err = match.UnscoredEligible(ctx, st, prof, now)
	t.UnscoredEligible = len(eligible)
	t.HasProfile = prof != nil && !prof.Empty()
	t.StudentMode = t.HasProfile && prof.StudentMode(now)
	return t, err
}
