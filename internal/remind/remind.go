// Package remind decides which reminders are due (interview / next step,
// application deadlines, follow-ups), applies the user's per-kind switches and
// quiet hours, and sends each reminder at most once.
//
// Invariants:
//   - Stateless candidates: what is due is a pure function of (jobs, now). The
//     only state is the `notified` table, so a missed reminder (app closed)
//     fires on the next tick and a restart never repeats one.
//   - Per item only the tightest reached lead is a candidate ("1 saat kala"
//     replaces "1 gün kala" when the app was closed in between), so one
//     appointment never wakes the user twice at once.
//   - Quiet hours defer, never drop: nothing is sent or marked while quiet.
//   - Keys embed the due time, so a rescheduled item reminds again.
package remind

import (
	"context"
	"fmt"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// Kind is a reminder category the user can switch off.
type Kind string

const (
	KindInterview Kind = "interview" // next-step time ("Ne zaman"), e.g. an interview
	KindDeadline  Kind = "deadline"  // application deadline of saved/preparing jobs
	KindFollowUp  Kind = "followup"  // 7/14 day follow-up after applying
)

// Lead times before the due time.
var (
	interviewLeads = []time.Duration{24 * time.Hour, time.Hour}
	deadlineLeads  = []time.Duration{72 * time.Hour, 24 * time.Hour}
)

// Candidate is one reminder that is due now (it may already have been sent).
type Candidate struct {
	Key   string
	Kind  Kind
	JobID int64
	Title string
	Body  string
	State model.UserState
	// JobTitle is the job posting title, for the click-through event.
	JobTitle string
}

// Config is the user's reminder preferences (stored as JSON in settings).
type Config struct {
	Interview  bool   `json:"interview"`
	Deadline   bool   `json:"deadline"`
	FollowUp   bool   `json:"followUp"`
	QuietOn    bool   `json:"quietOn"`
	QuietStart string `json:"quietStart"` // "HH:MM" local
	QuietEnd   string `json:"quietEnd"`   // "HH:MM" local
}

// DefaultConfig: everything on, quiet 22:00-08:00.
func DefaultConfig() Config {
	return Config{Interview: true, Deadline: true, FollowUp: true, QuietOn: true, QuietStart: "22:00", QuietEnd: "08:00"}
}

// Enabled reports whether a kind is switched on.
func (c Config) Enabled(k Kind) bool {
	switch k {
	case KindInterview:
		return c.Interview
	case KindDeadline:
		return c.Deadline
	case KindFollowUp:
		return c.FollowUp
	}
	return false
}

// parseClock parses "HH:MM" into minutes after midnight.
func parseClock(s string) (int, bool) {
	var h, m int
	if n, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil || n != 2 || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// Valid reports whether the quiet-hour fields parse.
func (c Config) Valid() bool {
	if !c.QuietOn {
		return true
	}
	_, a := parseClock(c.QuietStart)
	_, b := parseClock(c.QuietEnd)
	return a && b
}

// InQuiet reports whether now (local clock) falls in the quiet window. The
// window may wrap midnight (22:00-08:00); start == end means no quiet time.
func (c Config) InQuiet(now time.Time) bool {
	if !c.QuietOn {
		return false
	}
	s, ok1 := parseClock(c.QuietStart)
	e, ok2 := parseClock(c.QuietEnd)
	if !ok1 || !ok2 || s == e {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if s < e {
		return cur >= s && cur < e
	}
	return cur >= s || cur < e
}

func leadText(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d gün", int(d/(24*time.Hour)))
	case d >= 24*time.Hour:
		return "1 gün"
	default:
		return fmt.Sprintf("%d saat", int(d/time.Hour))
	}
}

// tightest returns the smallest lead that has been reached (remaining <= lead).
func tightest(leads []time.Duration, remaining time.Duration) (time.Duration, bool) {
	var best time.Duration
	found := false
	for _, l := range leads {
		if remaining <= l && (!found || l < best) {
			best, found = l, true
		}
	}
	return best, found
}

// Candidates returns every reminder due at now, before config and dedup.
func Candidates(jobs []model.TrackedJob, now time.Time) []Candidate {
	var out []Candidate
	byID := map[int64]model.TrackedJob{}
	for _, j := range jobs {
		byID[j.ID] = j
	}
	for _, it := range tracker.Items(jobs) {
		at := model.ParseTime(it.At)
		if at.IsZero() || !at.After(now) {
			continue
		}
		var kind Kind
		var leads []time.Duration
		var name string
		if it.Kind == "deadline" {
			kind, leads, name = KindDeadline, deadlineLeads, "Son başvuru"
		} else {
			kind, leads, name = KindInterview, interviewLeads, it.Label
		}
		lead, ok := tightest(leads, at.Sub(now))
		if !ok {
			continue
		}
		when := at.In(now.Location()).Format("2 Jan 15:04")
		out = append(out, Candidate{
			Key:      fmt.Sprintf("remind:%s:%d:%s:%s", kind, it.JobID, it.At, leadText(lead)),
			Kind:     kind,
			JobID:    it.JobID,
			Title:    fmt.Sprintf("%s: %s kaldı", name, leadText(lead)),
			Body:     fmt.Sprintf("%s · %s (%s)", it.Company, it.Title, when),
			State:    it.State,
			JobTitle: it.Title,
		})
	}
	for _, n := range tracker.FollowUpNotices(jobs, now) {
		var id int64
		if _, err := fmt.Sscanf(n.Key, "followup:%d:", &id); err != nil {
			continue
		}
		j := byID[id]
		out = append(out, Candidate{Key: n.Key, Kind: KindFollowUp, JobID: id, Title: n.Title, Body: n.Body, State: j.State, JobTitle: j.Title})
	}
	return out
}

// TodayCount counts today's (local date) deadlines and next steps plus due
// follow-ups: the "Bugün: N hatırlatma" figure.
func TodayCount(jobs []model.TrackedJob, now time.Time) int {
	y, m, d := now.Date()
	n := len(tracker.FollowUpNotices(jobs, now))
	for _, it := range tracker.Items(jobs) {
		at := model.ParseTime(it.At).In(now.Location())
		if ay, am, ad := at.Date(); ay == y && am == m && ad == d {
			n++
		}
	}
	return n
}

// Store is the part of the database the scheduler needs.
type Store interface {
	ListTracked(ctx context.Context) ([]model.TrackedJob, error)
	Notified(ctx context.Context, key string) (bool, error)
	MarkNotified(ctx context.Context, key string, at time.Time) error
}

// Scheduler sends due reminders once. Call Tick periodically.
type Scheduler struct {
	Store  Store
	Config func(ctx context.Context) Config
	// Send shows one notification; an error leaves it unmarked for a retry.
	Send func(Candidate) error
	Now  func() time.Time
}

// Tick sends what is due and not yet sent; returns the number sent and
// today's reminder count (for the tray).
func (s *Scheduler) Tick(ctx context.Context) (sent, today int, err error) {
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	jobs, err := s.Store.ListTracked(ctx)
	if err != nil {
		return 0, 0, err
	}
	today = TodayCount(jobs, now)
	cfg := DefaultConfig()
	if s.Config != nil {
		cfg = s.Config(ctx)
	}
	if cfg.InQuiet(now) {
		return 0, today, nil
	}
	for _, c := range Candidates(jobs, now) {
		if !cfg.Enabled(c.Kind) {
			continue
		}
		done, err := s.Store.Notified(ctx, c.Key)
		if err != nil {
			return sent, today, err
		}
		if done {
			continue
		}
		if err := s.Send(c); err != nil {
			return sent, today, err
		}
		if err := s.Store.MarkNotified(ctx, c.Key, now); err != nil {
			return sent, today, err
		}
		sent++
	}
	return sent, today, nil
}
