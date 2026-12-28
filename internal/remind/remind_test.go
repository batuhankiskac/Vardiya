package remind

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

type fakeStore struct {
	jobs []model.TrackedJob
	seen map[string]bool
}

func (f *fakeStore) ListTracked(context.Context) ([]model.TrackedJob, error) { return f.jobs, nil }
func (f *fakeStore) Notified(_ context.Context, k string) (bool, error)      { return f.seen[k], nil }
func (f *fakeStore) MarkNotified(_ context.Context, k string, _ time.Time) error {
	f.seen[k] = true
	return nil
}

var base = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func interviewJob(at time.Time) model.TrackedJob {
	return model.TrackedJob{ID: 1, Title: "Muhasebeci", Company: "Acme", State: model.StateInterview, NextAction: "Mülakat", NextActionAt: model.FormatTime(at)}
}

func run(t *testing.T, st *fakeStore, now time.Time, cfg Config) (int, []Candidate) {
	t.Helper()
	var got []Candidate
	s := &Scheduler{Store: st, Config: func(context.Context) Config { return cfg }, Now: func() time.Time { return now },
		Send: func(c Candidate) error { got = append(got, c); return nil }}
	n, _, err := s.Tick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n, got
}

func noQuiet() Config { c := DefaultConfig(); c.QuietOn = false; return c }

func TestInterviewLeadsFireOnceEach(t *testing.T) {
	at := base.Add(30 * time.Hour)
	st := &fakeStore{jobs: []model.TrackedJob{interviewJob(at)}, seen: map[string]bool{}}
	if n, _ := run(t, st, base, noQuiet()); n != 0 {
		t.Fatalf("30h before: want 0, got %d", n)
	}
	if n, _ := run(t, st, base.Add(7*time.Hour), noQuiet()); n != 1 {
		t.Fatalf("23h before: want 1, got %d", n)
	}
	if n, _ := run(t, st, base.Add(8*time.Hour), noQuiet()); n != 0 {
		t.Fatalf("dedup: want 0, got %d", n)
	}
	n, got := run(t, st, base.Add(29*time.Hour+30*time.Minute), noQuiet())
	if n != 1 || got[0].Kind != KindInterview {
		t.Fatalf("30min before: want 1 interview, got %d %+v", n, got)
	}
	if n, _ := run(t, st, at.Add(time.Minute), noQuiet()); n != 0 {
		t.Fatalf("after the time: want 0, got %d", n)
	}
}

func TestMissedLeadSendsOnlyTightest(t *testing.T) {
	at := base.Add(30 * time.Minute)
	st := &fakeStore{jobs: []model.TrackedJob{interviewJob(at)}, seen: map[string]bool{}}
	n, got := run(t, st, base, noQuiet())
	if n != 1 || got[0].Key == "" {
		t.Fatalf("want exactly one reminder, got %d", n)
	}
}

func TestReschedulingRemindsAgain(t *testing.T) {
	st := &fakeStore{jobs: []model.TrackedJob{interviewJob(base.Add(time.Hour))}, seen: map[string]bool{}}
	run(t, st, base, noQuiet())
	st.jobs = []model.TrackedJob{interviewJob(base.Add(2 * time.Hour))}
	if n, _ := run(t, st, base, noQuiet()); n != 1 {
		t.Fatalf("moved item should remind again, got %d", n)
	}
}

func TestDeadlineLeadsOnlyForOpenStates(t *testing.T) {
	dl := base.Add(60 * time.Hour)
	saved := model.TrackedJob{ID: 2, Title: "T", Company: "C", State: model.StateSaved, Deadline: model.FormatTime(dl)}
	applied := model.TrackedJob{ID: 3, Title: "T", Company: "C", State: model.StateApplied, Deadline: model.FormatTime(dl)}
	st := &fakeStore{jobs: []model.TrackedJob{saved, applied}, seen: map[string]bool{}}
	n, got := run(t, st, base, noQuiet())
	if n != 1 || got[0].JobID != 2 || got[0].Kind != KindDeadline {
		t.Fatalf("want one deadline reminder for saved job, got %d %+v", n, got)
	}
}

func TestFollowUpOnce(t *testing.T) {
	j := model.TrackedJob{ID: 4, Title: "T", Company: "C", State: model.StateApplied, AppliedAt: model.FormatTime(base.AddDate(0, 0, -8))}
	st := &fakeStore{jobs: []model.TrackedJob{j}, seen: map[string]bool{}}
	n, got := run(t, st, base, noQuiet())
	if n != 1 || got[0].Kind != KindFollowUp || got[0].JobID != 4 {
		t.Fatalf("want one follow-up, got %d %+v", n, got)
	}
	if n, _ := run(t, st, base.Add(time.Hour), noQuiet()); n != 0 {
		t.Fatal("follow-up repeated")
	}
}

func TestKindSwitchOff(t *testing.T) {
	st := &fakeStore{jobs: []model.TrackedJob{interviewJob(base.Add(time.Hour))}, seen: map[string]bool{}}
	cfg := noQuiet()
	cfg.Interview = false
	if n, _ := run(t, st, base, cfg); n != 0 {
		t.Fatal("disabled kind sent")
	}
	// Switching it on later still delivers (nothing was marked).
	if n, _ := run(t, st, base, noQuiet()); n != 1 {
		t.Fatal("re-enabled kind not delivered")
	}
}

func TestQuietHoursDeferNotDrop(t *testing.T) {
	at := time.Date(2026, 3, 10, 8, 30, 0, 0, time.UTC)
	st := &fakeStore{jobs: []model.TrackedJob{interviewJob(at)}, seen: map[string]bool{}}
	quiet := time.Date(2026, 3, 10, 7, 45, 0, 0, time.UTC)
	if n, _ := run(t, st, quiet, DefaultConfig()); n != 0 {
		t.Fatal("sent during quiet hours")
	}
	if n, _ := run(t, st, time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), DefaultConfig()); n != 1 {
		t.Fatal("deferred reminder not delivered after quiet hours")
	}
}

func TestInQuietWrapAndEdges(t *testing.T) {
	c := DefaultConfig()
	at := func(h, m int) time.Time { return time.Date(2026, 1, 1, h, m, 0, 0, time.UTC) }
	cases := map[time.Time]bool{at(22, 0): true, at(23, 59): true, at(0, 0): true, at(7, 59): true, at(8, 0): false, at(12, 0): false, at(21, 59): false}
	for tm, want := range cases {
		if got := c.InQuiet(tm); got != want {
			t.Errorf("%v: got %v want %v", tm.Format("15:04"), got, want)
		}
	}
	c.QuietStart, c.QuietEnd = "13:00", "14:00"
	if !c.InQuiet(at(13, 30)) || c.InQuiet(at(14, 0)) {
		t.Error("non-wrapping window wrong")
	}
	c.QuietEnd = "13:00"
	if c.InQuiet(at(13, 0)) {
		t.Error("start==end must mean no quiet time")
	}
	c.QuietStart = "bad"
	if c.Valid() || c.InQuiet(at(13, 0)) {
		t.Error("bad clock must be invalid and inactive")
	}
}

func TestTodayCount(t *testing.T) {
	jobs := []model.TrackedJob{
		interviewJob(base.Add(2 * time.Hour)),
		interviewJob(base.Add(48 * time.Hour)),
	}
	jobs[1].ID = 9
	if n := TodayCount(jobs, base, DefaultConfig()); n != 1 {
		t.Fatalf("want 1, got %d", n)
	}
}

func TestCandidateTextsFollowLanguageButKeysDoNot(t *testing.T) {
	at := base.Add(30 * time.Minute)
	job := interviewJob(at)
	job.NextAction = ""
	tr := CandidatesIn([]model.TrackedJob{job}, base, "tr")
	en := CandidatesIn([]model.TrackedJob{job}, base, "en")
	if len(tr) != 1 || len(en) != 1 {
		t.Fatalf("want one candidate each, got %d/%d", len(tr), len(en))
	}
	if tr[0].Key != en[0].Key {
		t.Fatalf("keys differ by language: %q vs %q", tr[0].Key, en[0].Key)
	}
	if tr[0].Title != "Sonraki adım: 30 dakika kaldı" {
		t.Errorf("tr title = %q", tr[0].Title)
	}
	if en[0].Title != "Next step: 30 minutes left" {
		t.Errorf("en title = %q", en[0].Title)
	}
	if en[0].Body != "Acme · Muhasebeci (10 Mar 12:30)" || tr[0].Body != "Acme · Muhasebeci (10 Mar 12:30)" {
		t.Errorf("bodies = %q / %q", tr[0].Body, en[0].Body)
	}
}

func TestFollowUpInEnglish(t *testing.T) {
	applied := base.Add(-8 * 24 * time.Hour)
	job := model.TrackedJob{ID: 7, Title: "Nurse", Company: "Acme", State: model.StateApplied, AppliedAt: model.FormatTime(applied)}
	got := CandidatesIn([]model.TrackedJob{job}, base, "en")
	if len(got) != 1 || got[0].Kind != KindFollowUp {
		t.Fatalf("want one follow-up, got %+v", got)
	}
	if got[0].Title != "Application follow-up: 8 days" || got[0].Body != "Acme · Nurse — 8 days since you applied, still no reply." {
		t.Errorf("en follow-up = %q / %q", got[0].Title, got[0].Body)
	}
}

func TestSchedulerUsesLang(t *testing.T) {
	st := &fakeStore{jobs: []model.TrackedJob{interviewJob(base.Add(30 * time.Minute))}, seen: map[string]bool{}}
	var got []Candidate
	s := &Scheduler{Store: st, Config: func(context.Context) Config { return noQuiet() }, Now: func() time.Time { return base },
		Lang: func(context.Context) string { return "en" },
		Send: func(c Candidate) error { got = append(got, c); return nil }}
	if _, _, err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Mülakat: 30 minutes left" {
		t.Fatalf("got %+v", got)
	}
}
