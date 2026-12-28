package remind

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Round 83, reviewer B. The user was reminded of a deadline and then merges the two
// copies of that job: the kept copy has the same deadline, which is no new one.
func TestR83BOneDeadlineOneReminderAfterAMerge(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		merge bool
		other time.Duration // the deadline of the kept posting against that of the copy
		want  int           // reminders after the first one
	}{
		{"control: not merged", false, 0, 0},
		{"control: the kept posting ends on another day", true, 24 * time.Hour, 1},
		{"merged", true, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			now := time.Now().UTC().Truncate(time.Second)
			end := now.Add(47 * time.Hour)
			job := func(src model.ATS, id string, at time.Time) model.Job {
				return model.Job{CanonicalKey: id, Source: src, SourceID: id, URL: "https://x/" + id, Title: "Nurse", Company: "Acme", CompanySlug: "acme", DeadlineAt: model.FormatTime(at),
					Postings: []model.Posting{{Source: src, SourceID: id, URL: "https://x/" + id}}}
			}
			if _, _, err := st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{job(model.ATSLever, "a", end), job(model.ATSGreenhouse, "b", end.Add(c.other))}); err != nil {
				t.Fatal(err)
			}
			var a, b int64
			st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = 'a'`).Scan(&a)
			st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = 'b'`).Scan(&b)
			if err := st.SetUserState(ctx, a, model.StateSaved); err != nil {
				t.Fatal(err)
			}
			var sent []string
			s := &Scheduler{Store: st, Now: func() time.Time { return now }, Config: func(context.Context) Config { return Config{Deadline: true} },
				Send: func(c Candidate) error { sent = append(sent, c.Title+" / "+c.Body); return nil }}
			tick := func() {
				if _, _, err := s.Tick(ctx); err != nil {
					t.Fatal(err)
				}
			}
			tick()
			if len(sent) != 1 {
				t.Fatalf("before: %q", sent)
			}
			if c.merge {
				if err := st.MergeJobs(ctx, a, b, model.FormatTime(now)); err != nil {
					t.Fatal(err)
				}
			}
			now = now.Add(time.Minute)
			tick()
			if got := len(sent) - 1; got != c.want {
				t.Errorf("%d more reminders, want %d: %q", got, c.want, sent)
			}
		})
	}
}

// Quiet hours defer and never drop (package comment): an appointment inside or right after
// the quiet hours, entered the evening before, is still reminded of once. Also over the
// change to summer time in Berlin.
func TestR83BAppointmentEnteredTheEveningBefore(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	for _, c := range []struct {
		name        string
		entered, at time.Time
	}{
		{"control: 21:00 for 07:30", time.Date(2027, 6, 2, 21, 0, 0, 0, berlin), time.Date(2027, 6, 3, 7, 30, 0, 0, berlin)},
		{"control: 22:30 for 09:30", time.Date(2027, 6, 2, 22, 30, 0, 0, berlin), time.Date(2027, 6, 3, 9, 30, 0, 0, berlin)},
		{"control: 22:30 for 09:30, clocks change", time.Date(2027, 3, 27, 22, 30, 0, 0, berlin), time.Date(2027, 3, 28, 9, 30, 0, 0, berlin)},
		{"22:30 for 07:30", time.Date(2027, 6, 2, 22, 30, 0, 0, berlin), time.Date(2027, 6, 3, 7, 30, 0, 0, berlin)},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if _, _, err := st.UpsertJobs(ctx, model.FormatTime(c.entered), []model.Job{{CanonicalKey: "a", Source: model.ATSLever, SourceID: "a", URL: "https://x/a", Title: "Nurse", Company: "Acme", CompanySlug: "acme",
				Postings: []model.Posting{{Source: model.ATSLever, SourceID: "a", URL: "https://x/a"}}}}); err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB().Exec(`UPDATE jobs SET user_state = 'interview'; INSERT INTO job_tracking(job_id, next_action, next_action_at) SELECT id, 'Interview', ? FROM jobs`, model.FormatTime(c.at)); err != nil {
				t.Fatal(err)
			}
			sent := 0
			now := c.entered
			s := &Scheduler{Store: st, Now: func() time.Time { return now }, Config: func(context.Context) Config { return DefaultConfig() }, Send: func(Candidate) error { sent++; return nil }}
			for ; now.Before(c.at); now = now.Add(5 * time.Minute) {
				if _, _, err := s.Tick(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if sent == 0 {
				t.Error("never reminded")
			}
			if sent > 1 && c.at.Hour() < 8 {
				t.Errorf("%d reminders, the night was to stay quiet", sent)
			}
		})
	}
}
