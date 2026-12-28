package remind

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

var r54cLoc = time.FixedZone("TRT", 3*3600)

func r54cApplied(id int64, at time.Time) model.TrackedJob {
	return model.TrackedJob{ID: id, State: model.StateApplied, AppliedAt: model.FormatTime(at), Company: "Acme", Title: fmt.Sprint("Hemşire ", id)}
}

// The app was closed on the due day: the notice must state the days that have
// really passed since the application, not the milestone.
func TestR54CFollowUpSaysTheRealDays(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, r54cLoc)
	for _, days := range []int{7, 14, 12, 26} { // 7 and 14 are the controls
		for lang, unit := range map[string]string{"tr": "gün", "en": "days"} {
			c := CandidatesIn([]model.TrackedJob{r54cApplied(1, now.AddDate(0, 0, -days))}, now, lang)
			if len(c) != 1 {
				t.Fatalf("%d days: %d reminders, want 1", days, len(c))
			}
			want := fmt.Sprintf("%d %s", days, unit)
			if !strings.Contains(c[0].Body, want) {
				t.Errorf("applied %d days ago (%s): %q does not say %q", days, lang, c[0].Body, want)
			}
		}
	}
}

type r54cStore struct {
	jobs []model.TrackedJob
	seen map[string]bool
}

func (s *r54cStore) ListTracked(context.Context) ([]model.TrackedJob, error) { return s.jobs, nil }
func (s *r54cStore) Notified(_ context.Context, k string) (bool, error)      { return s.seen[k], nil }
func (s *r54cStore) MarkNotified(_ context.Context, k string, _ time.Time) error {
	s.seen[k] = true
	return nil
}

// The user had the follow-up reminders switched off and turns them on: only
// applications whose time has just come are worth a notification, not each one
// of the last year.
func TestR54COldApplicationsAreNoFlood(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, r54cLoc)
	st := &r54cStore{seen: map[string]bool{}}
	for i := range 200 {
		st.jobs = append(st.jobs, r54cApplied(int64(i+1), now.AddDate(0, 0, -60-i)))
	}
	st.jobs = append(st.jobs, r54cApplied(1000, now.AddDate(0, 0, -8)))
	cfg := DefaultConfig()
	cfg.FollowUp = false
	fresh, old := 0, 0
	s := &Scheduler{Store: st, Config: func(context.Context) Config { return cfg }, Now: func() time.Time { return now },
		Send: func(c Candidate) error {
			if c.JobID == 1000 {
				fresh++
			} else {
				old++
			}
			return nil
		}}
	if n, _, err := s.Tick(context.Background()); n != 0 || err != nil { // control: switched off
		t.Fatalf("switched off: %d sent, %v", n, err)
	}
	cfg.FollowUp = true
	if _, _, err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fresh != 1 { // control: the one of last week
		t.Fatalf("application of 8 days ago: %d reminders, want 1", fresh)
	}
	if old != 0 {
		t.Errorf("%d notifications at once for applications 60 to 259 days old", old)
	}
}

// A next step planned for today without a time silences the "no reply yet"
// reminder like one with a time does.
func TestR54CStepTodayWithoutATimeSilencesTheFollowUp(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, r54cLoc)
	follow := func(next time.Time) bool {
		j := r54cApplied(1, now.AddDate(0, 0, -8))
		j.NextAction, j.NextActionAt = "İK'yı ara", model.FormatTime(next)
		for _, c := range CandidatesIn([]model.TrackedJob{j}, now, "tr") {
			if c.Kind == KindFollowUp {
				return true
			}
		}
		return false
	}
	day := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, r54cLoc) }
	if !follow(day(20, 0)) || follow(day(21, 18)) || follow(day(22, 0)) { // controls: yesterday, today 18:00, tomorrow
		t.Fatal("controls: yesterday's step must not silence it, one later today or tomorrow must")
	}
	if follow(day(21, 0)) {
		t.Error("the step is planned for today, and the user is still told that nothing happens")
	}
}
