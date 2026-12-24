package remind

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Weeks of reminders with a real database: the computer sleeps and travels, sending
// fails, kinds and quiet hours are changed, the UI language too. Each appointment
// and deadline the user could be told of in time is told, each lead once.
func TestBughuntR39CReminderWeeks(t *testing.T) {
	ctx := context.Background()
	var zones []*time.Location
	for _, n := range []string{"Europe/Istanbul", "Europe/Berlin", "America/New_York", "Asia/Baku"} {
		if l, err := time.LoadLocation(n); err == nil {
			zones = append(zones, l)
		}
	}
	for seed := int64(1); seed <= 3 && !t.Failed(); seed++ {
		r := rand.New(rand.NewSource(seed))
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		loc := zones[r.Intn(len(zones))]
		now := time.Date(2026, 10, 15+r.Intn(10), 9, 0, 0, 0, loc)
		end := now.AddDate(0, 0, 25)
		type item struct {
			id       int64
			at       time.Time
			deadline bool
			chance   time.Duration // awake, allowed and in time
			told     int
		}
		items := map[int64]*item{}
		for i := range 10 {
			ids, _, err := st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{{CanonicalKey: fmt.Sprint("k", i), Source: model.ATSLever, SourceID: fmt.Sprint(i),
				URL: "https://x/", Title: fmt.Sprint("Role ", i), Company: "Acme", CompanySlug: "acme"}})
			if err != nil {
				t.Fatal(err)
			}
			it := &item{id: ids[0], deadline: i%2 == 0, at: now.Add(time.Duration(30+r.Intn(24*22)) * time.Hour).Add(time.Duration(r.Intn(60)) * time.Minute).Truncate(time.Minute)}
			u, state := model.TrackingUpdate{}, model.StateSaved
			if it.deadline {
				u.DeadlineAt = model.FormatTime(it.at)
			} else {
				u.NextActionAt, state = model.FormatTime(it.at), model.StateInterview
			}
			if err := st.SetUserState(ctx, it.id, state); err != nil {
				t.Fatal(err)
			}
			if err := st.SaveTracking(ctx, it.id, u); err != nil {
				t.Fatal(err)
			}
			items[it.id] = it
		}
		cfg, lang, broken := DefaultConfig(), "tr", false
		seen := map[string]bool{}
		s := &Scheduler{Store: st, Config: func(context.Context) Config { return cfg }, Lang: func(context.Context) string { return lang }, Now: func() time.Time { return now },
			Send: func(c Candidate) error {
				if broken {
					return errors.New("no permission")
				}
				if cfg.InQuiet(now) || !cfg.Enabled(c.Kind) {
					t.Errorf("seed %d %s: %s sent in quiet hours or while off", seed, now, c.Key)
				}
				if seen[c.Key] {
					t.Errorf("seed %d %s: %s sent twice", seed, now, c.Key)
				}
				seen[c.Key] = true
				it := items[c.JobID]
				if it.told++; it.told > 2 || !it.at.Add(24*time.Hour).After(now) {
					t.Errorf("seed %d %s: reminder %d for %s", seed, now, it.told, it.at)
				}
				if left := it.at.Sub(now); left > 0 && left < 90*time.Minute && !strings.Contains(c.Title, "1 ") {
					t.Errorf("seed %d %s: %q for %s", seed, now, c.Title, it.at)
				}
				return nil
			}}
		for now.Before(end) {
			switch r.Intn(400) {
			case 0:
				broken = !broken
			case 1:
				lang = map[string]string{"tr": "en", "en": "tr"}[lang]
			case 2:
				cfg.Interview = !cfg.Interview
			case 3:
				cfg.Deadline = !cfg.Deadline
			case 4:
				cfg.QuietOn = !cfg.QuietOn
			case 5:
				now = now.In(zones[r.Intn(len(zones))])
			case 6, 7, 8:
				now = now.Add(time.Duration(1+r.Intn(30)) * time.Hour)
			}
			if _, _, err := s.Tick(ctx); err != nil && !broken {
				t.Fatal(err)
			}
			for _, it := range items {
				left, lead := it.at.Sub(now), 24*time.Hour
				if it.deadline {
					lead *= 3
				}
				if left > 0 && left <= lead && !broken && !cfg.InQuiet(now) && (it.deadline && cfg.Deadline || !it.deadline && cfg.Interview) {
					if it.chance++; it.told == 0 {
						t.Errorf("seed %d %s: nothing said of %s", seed, now, it.at)
					}
				}
			}
			now = now.Add(10 * time.Minute)
		}
		st.Close()
	}
}
