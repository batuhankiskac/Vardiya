package remind

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

type r34cStore struct {
	jobs []model.TrackedJob
	keys map[string]bool
}

func (s *r34cStore) ListTracked(context.Context) ([]model.TrackedJob, error) { return s.jobs, nil }
func (s *r34cStore) Notified(_ context.Context, k string) (bool, error)      { return s.keys[k], nil }
func (s *r34cStore) MarkNotified(_ context.Context, k string, _ time.Time) error {
	s.keys[k] = true
	return nil
}

// sentBetween ticks every ten minutes and returns "time title" of what is sent.
func (s *r34cStore) sentBetween(t *testing.T, from, to time.Time, lang string) []string {
	t.Helper()
	var out []string
	now := from
	sch := &Scheduler{Store: s, Now: func() time.Time { return now }, Lang: func(context.Context) string { return lang },
		Send: func(c Candidate) error {
			out = append(out, now.Format("2 15:04 ")+c.Title+" / "+c.Body)
			return nil
		}}
	for ; now.Before(to); now = now.Add(10 * time.Minute) {
		if _, _, err := sch.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// The date picker starts with 00:00. A next step or deadline without a time was
// never reminded of when the app was first open on the day itself.
func TestBughuntR34CDateWithoutTime(t *testing.T) {
	loc := time.FixedZone("TRT", 3*3600)
	day := func(d, h int) time.Time { return time.Date(2027, 6, d, h, 0, 0, 0, loc) }
	action := model.TrackedJob{ID: 1, Title: "Nurse", Company: "Acme", State: model.StateInterview, NextAction: "Interview", NextActionAt: model.FormatTime(day(5, 0))}
	deadline := model.TrackedJob{ID: 2, Title: "Nurse", Company: "Acme", State: model.StateSaved, Deadline: model.FormatTime(day(5, 0))}
	timed := action
	timed.NextActionAt = model.FormatTime(day(5, 14))
	for _, tc := range []struct {
		name string
		job  model.TrackedJob
		from time.Time
		want []string
	}{
		{"step, opened on the day", action, day(5, 9), []string{"5 09:00 Interview: today / Acme · Nurse (5 Jun)"}},
		{"step, open all the time", action, day(3, 9), []string{"4 08:00 Interview: 1 day left / Acme · Nurse (5 Jun)", "5 08:00 Interview: today / Acme · Nurse (5 Jun)"}},
		{"step, opened a day late", action, day(6, 9), nil},
		{"deadline, opened on the day", deadline, day(5, 9), []string{"5 09:00 Application deadline: today / Acme · Nurse (5 Jun)"}},
		{"deadline, open all the time", deadline, day(1, 9), []string{"2 08:00 Application deadline: 3 days left / Acme · Nurse (5 Jun)", "4 08:00 Application deadline: 1 day left / Acme · Nurse (5 Jun)"}},
		{"deadline, opened a day late", deadline, day(6, 9), nil},
		{"step with a time", timed, day(3, 9), []string{"4 14:00 Interview: 1 day left / Acme · Nurse (5 Jun 14:00)", "5 13:00 Interview: 1 hour left / Acme · Nurse (5 Jun 14:00)"}},
		{"step with a time, too late", timed, day(5, 15), nil},
	} {
		s := &r34cStore{jobs: []model.TrackedJob{tc.job}, keys: map[string]bool{}}
		got := s.sentBetween(t, tc.from, day(8, 0), "en")
		if len(got) != len(tc.want) {
			t.Errorf("%s: sent %q, want %q", tc.name, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s: sent %q, want %q", tc.name, got[i], tc.want[i])
			}
		}
	}
}
