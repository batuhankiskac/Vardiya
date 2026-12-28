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
//   - Keys are language-independent (always built with the Turkish lead text,
//     as before i18n), so switching the UI language never re-sends a reminder.
//     Only Title/Body follow the language.
package remind

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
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

	at    time.Time
	timed bool   // at names an hour, not only a day
	lead  string // the end of Key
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

// beforeQuietEnds reports an appointment that is over the night: held back until the quiet
// hours end, its reminder would never come. One entered during them is reminded of at once.
func (c Config) beforeQuietEnds(cand Candidate, now time.Time) bool {
	if cand.Kind != KindInterview || !cand.timed {
		return false
	}
	for t := now; !t.After(cand.at); t = t.Add(15 * time.Minute) {
		if !c.InQuiet(t) {
			return false
		}
	}
	return true
}

// leadText is the Turkish lead used inside reminder keys. Do not localise it:
// changing a key would send already-delivered reminders again.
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

// timeLeft is the time really left, as shown in a notification title. A
// reminder held back by quiet hours comes later than its nominal lead.
func timeLeft(lang string, d time.Duration) string {
	if d > 23*time.Hour+30*time.Minute {
		n := int(d.Round(24*time.Hour) / (24 * time.Hour))
		return i18n.TN(lang, "remind.lead.days", n, n)
	}
	if d < 45*time.Minute {
		n := max(1, int(d.Round(time.Minute)/time.Minute))
		return i18n.TN(lang, "remind.lead.minutes", n, n)
	}
	n := max(1, int(d.Round(time.Hour)/time.Hour))
	return i18n.TN(lang, "remind.lead.hours", n, n)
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

// CandidatesIn returns every reminder due at now, before config and dedup,
// with titles and bodies in lang (keys are the same in every language).
func CandidatesIn(jobs []model.TrackedJob, now time.Time, lang string) []Candidate {
	var out []Candidate
	byID := map[int64]model.TrackedJob{}
	for _, j := range jobs {
		byID[j.ID] = j
	}
	for _, it := range tracker.Items(jobs) {
		at := tracker.ItemTime(it, now.Location())
		if at.IsZero() {
			continue
		}
		// Midnight is a date without a time (the date pickers start with it): the
		// whole day counts, as in the calendar export and the Takip screen.
		y, m, d := at.Date()
		dateOnly := at.Equal(time.Date(y, m, d, 0, 0, 0, 0, now.Location()))
		end := at
		if dateOnly {
			end = time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
		}
		if !end.After(now) {
			continue
		}
		var kind Kind
		var leads []time.Duration
		var name string
		if it.Kind == "deadline" {
			kind, leads, name = KindDeadline, deadlineLeads, i18n.T(lang, "remind.deadline")
		} else {
			// The label is the user's own next-action text; only the default is ours.
			kind, leads, name = KindInterview, interviewLeads, it.Label
			if strings.TrimSpace(byID[it.JobID].NextAction) == "" {
				name = i18n.T(lang, "remind.nextStep")
			}
		}
		lead, ok := tightest(leads, at.Sub(now))
		if !ok {
			continue
		}
		when := i18n.ShortDateTime(lang, at)
		if it.Kind == "deadline" && model.IsEndOfDay(model.ParseTime(it.At)) { // a date only
			when = strings.TrimSuffix(when, at.Format(" 15:04"))
		}
		left := at.Sub(now)
		// Whole days, as in the lists, also when the clock changes. On the day itself
		// the hours are said.
		ny, nm, nd := now.Date()
		wholeDays := at.Sub(time.Date(ny, nm, nd, 0, 0, 0, 0, now.Location()))
		if it.Kind == "deadline" && model.IsEndOfDay(model.ParseTime(it.At)) && wholeDays > 26*time.Hour {
			left = time.Date(y, m, d, 0, 0, 0, 0, now.Location()).Sub(time.Date(ny, nm, nd, 0, 0, 0, 0, now.Location())).Round(24 * time.Hour)
		}
		title := i18n.T(lang, "remind.title", name, timeLeft(lang, left))
		if dateOnly {
			when = strings.TrimSuffix(when, " 00:00")
			if at.After(now) {
				lead = max(lead, 24*time.Hour) // the last reminder comes on the day itself
				title = i18n.T(lang, "remind.title", name, timeLeft(lang, wholeDays.Round(24*time.Hour)))
			} else {
				title = i18n.T(lang, "remind.titleToday", name)
			}
		}
		out = append(out, Candidate{
			Key:      fmt.Sprintf("remind:%s:%d:%s:%s", kind, it.JobID, it.At, leadText(lead)),
			Kind:     kind,
			at:       at,
			timed:    !dateOnly,
			lead:     leadText(lead),
			JobID:    it.JobID,
			Title:    title,
			Body:     i18n.T(lang, "remind.body", it.Company, it.Title, when),
			State:    it.State,
			JobTitle: it.Title,
		})
	}
	for _, n := range tracker.FollowUpNotices(jobs, now) {
		j := byID[n.JobID]
		title := i18n.T(lang, "remind.followUp.title", n.Days)
		body := i18n.T(lang, "remind.followUp.body", j.Company, j.Title, n.Days)
		out = append(out, Candidate{Key: n.Key, Kind: KindFollowUp, JobID: n.JobID, Title: title, Body: body, State: j.State, JobTitle: j.Title})
	}
	return out
}

// JobIDFromKey extracts the job id from a notification key: "remind:<kind>:<id>:..."
// produced here, or "followup:<id>:..." produced by tracker. It is the single
// parser of both key formats and lives in this package because remind already
// imports tracker (tracker must not import remind back). ok is false for any
// other key, e.g. the "remind:test:<n>" self-test id, which carries no job.
func JobIDFromKey(key string) (id int64, ok bool) {
	var rest string
	switch {
	case strings.HasPrefix(key, model.NoticeFollowUpPrefix):
		rest = key[len(model.NoticeFollowUpPrefix):]
	case strings.HasPrefix(key, "remind:"):
		rest = key[len("remind:"):]
		// The kind segment is lowercase letters (deadline, interview).
		i := strings.IndexByte(rest, ':')
		if i <= 0 || !lowerLetters(rest[:i]) {
			return 0, false
		}
		rest = rest[i+1:]
	default:
		return 0, false
	}
	i := strings.IndexByte(rest, ':')
	if i <= 0 {
		return 0, false
	}
	for _, c := range rest[:i] {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(rest[:i], 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func lowerLetters(s string) bool {
	for _, c := range s {
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return len(s) > 0
}

// TodayCount counts today's (local date) deadlines and next steps plus due
// follow-ups: the "Bugün: N hatırlatma" figure.
func TodayCount(jobs []model.TrackedJob, now time.Time, cfg Config) int {
	y, m, d := now.Date()
	today := func(t time.Time) bool {
		ty, tm, td := t.In(now.Location()).Date()
		return ty == y && tm == m && td == d
	}
	n := 0
	for _, j := range jobs {
		applied := model.ParseTime(j.AppliedAt)
		if !cfg.FollowUp || j.State != model.StateApplied || applied.IsZero() || tracker.StepAhead(j, now) {
			continue
		}
		for _, days := range tracker.FollowUpMilestones {
			due := applied.Add(time.Duration(days) * 24 * time.Hour).In(now.Location())
			shown := due // later when it falls into the quiet hours
			for i := 0; i < 96 && cfg.InQuiet(shown); i++ {
				shown = shown.Add(15 * time.Minute)
			}
			if today(due) || today(shown) {
				n++
				break
			}
		}
	}
	for _, it := range tracker.Items(jobs) {
		if it.Kind == "deadline" && !cfg.Deadline || it.Kind != "deadline" && !cfg.Interview {
			continue // switched off: no reminder comes
		}
		at := tracker.ItemTime(it, now.Location())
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
	// Lang returns the UI language for notification texts (nil = Turkish).
	Lang func(ctx context.Context) string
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
	cfg := DefaultConfig()
	if s.Config != nil {
		cfg = s.Config(ctx)
	}
	today = TodayCount(jobs, now, cfg)
	quiet := cfg.InQuiet(now)
	lang := i18n.Default
	if s.Lang != nil {
		lang = s.Lang(ctx)
	}
	for _, c := range CandidatesIn(jobs, now, lang) {
		if !cfg.Enabled(c.Kind) || quiet && !cfg.beforeQuietEnds(c, now) {
			continue
		}
		done, err := s.Store.Notified(ctx, c.Key)
		if err != nil {
			return sent, today, err
		}
		for i := 0; quiet && !done && i < len(interviewLeads); i++ { // one earlier is enough
			done, err = s.Store.Notified(ctx, strings.TrimSuffix(c.Key, c.lead)+leadText(interviewLeads[i]))
			if err != nil {
				return sent, today, err
			}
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
