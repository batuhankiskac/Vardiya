package remind

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR84AQuiet(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Istanbul")
	d := func(day, h, m int) time.Time { return time.Date(2027, 6, day, h, m, 0, 0, loc) }
	night := DefaultConfig()
	byDay := DefaultConfig()
	byDay.QuietStart, byDay.QuietEnd = "09:00", "18:00"
	for _, c := range []struct {
		name        string
		cfg         Config
		entered, at time.Time
		quiet, sent int // reminders inside the quiet hours, and all
	}{
		{"control: 07:30 entered at 22:11", night, d(2, 22, 11), d(3, 7, 30), 1, 1},
		{"control: 08:30 entered at 22:11", night, d(2, 22, 11), d(3, 8, 30), 0, 1},
		{"control: 09:30 entered at 22:11", night, d(2, 22, 11), d(3, 9, 30), 0, 1},
		{"control: 07:30 entered at 21:00", night, d(2, 21, 0), d(3, 7, 30), 0, 1},
		{"08:00 entered at 22:11", night, d(2, 22, 11), d(3, 8, 0), 1, 1},
		{"08:05 entered at 22:11", night, d(2, 22, 11), d(3, 8, 5), 0, 1},
		{"08:10 entered at 22:11", night, d(2, 22, 11), d(3, 8, 10), 0, 1},
		{"by day, a week before", byDay, d(2, 8, 0), d(9, 15, 0), 0, 1},
		{"by day, 15:00 entered at 10:00", byDay, d(2, 10, 0), d(2, 15, 0), 1, 1},
		{"date only", night, d(2, 22, 30), d(3, 0, 0), 0, 1},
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
			quiet, sent := 0, 0
			now := c.entered
			s := &Scheduler{Store: st, Now: func() time.Time { return now }, Config: func(context.Context) Config { return c.cfg }, Send: func(x Candidate) error {
				sent++
				if c.cfg.InQuiet(now) {
					quiet++
				}
				t.Log(now.Format("02 15:04"), x.Title)
				return nil
			}}
			end := c.at.Add(24 * time.Hour)
			for ; now.Before(end); now = now.Add(time.Minute) {
				if _, _, err := s.Tick(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if quiet != c.quiet || sent < c.sent {
				t.Errorf("%d in the quiet hours, want %d; %d in all", quiet, c.quiet, sent)
			}
		})
	}
}

// A wrong merge that is undone.
func TestR84AUndoneMerge(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name        string
		merge       bool
		keptTracked bool
	}{{"control: never merged", false, false}, {"merged by mistake and undone", true, false}} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			now := time.Now().UTC().Truncate(time.Second)
			end := now.Add(20 * time.Hour)
			job := func(src model.ATS, id string) model.Job {
				return model.Job{CanonicalKey: id, Source: src, SourceID: id, URL: "https://x/" + id, Title: "Nurse " + id, Company: "Acme", CompanySlug: "acme", DeadlineAt: model.FormatTime(end),
					Postings: []model.Posting{{Source: src, SourceID: id, URL: "https://x/" + id}}}
			}
			if _, _, err := st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{job(model.ATSLever, "a"), job(model.ATSGreenhouse, "b")}); err != nil {
				t.Fatal(err)
			}
			var a, b int64
			st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = 'a'`).Scan(&a)
			st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = 'b'`).Scan(&b)
			_ = st.SetUserState(ctx, a, model.StateSaved)
			var sent []int64
			s := &Scheduler{Store: st, Now: func() time.Time { return now }, Config: func(context.Context) Config { return Config{Deadline: true} },
				Send: func(c Candidate) error { sent = append(sent, c.JobID); return nil }}
			_, _, _ = s.Tick(ctx)
			if len(sent) != 1 || sent[0] != a {
				t.Fatal(sent)
			}
			if c.merge {
				if err := st.MergeJobs(ctx, a, b, model.FormatTime(now)); err != nil {
					t.Fatal(err)
				}
				if err := st.UnmergeJob(ctx, a); err != nil {
					t.Fatal(err)
				}
			}
			if err := st.SetUserState(ctx, b, model.StateSaved); err != nil {
				t.Fatal(err)
			}
			_, _, _ = s.Tick(ctx)
			if len(sent) != 2 || sent[1] != b {
				t.Errorf("reminders %v: job %d, another posting saved now, ends in 20 hours and nothing says so", sent, b)
			}
		})
	}
}
