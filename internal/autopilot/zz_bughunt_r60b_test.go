package autopilot

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r60bReady(t *testing.T, deadline string) *env {
	t.Helper()
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	j := standardJobs()[0]
	j.DeadlineAt = deadline
	e.seed("2026-12-16T06:30:00Z", j)
	e.mustRun("fetch")
	e.ext.complete(t, e.ids["Backend Developer Intern"])
	return e
}

// The notice was shown but the disk is full, so that it was shown cannot be
// stored: it must not come again every 30 seconds.
func TestR60BNoticeNotRecordedIsNotRepeated(t *testing.T) {
	for _, full := range []bool{false, true} { // false = control
		e := r60bReady(t, "")
		if full {
			if _, err := e.st.DB().Exec(`CREATE TRIGGER full BEFORE UPDATE OF notified_at ON autopilot_jobs WHEN NEW.notified_at <> ''
				BEGIN SELECT RAISE(ABORT, 'database or disk is full'); END`); err != nil {
				t.Fatal(err)
			}
		}
		for range 10 { // five minutes
			if e.run.HasWork(ctx) {
				_, _ = e.run.Run(ctx, "tick")
			}
			e.clock = e.clock.Add(30 * time.Second)
		}
		if len(e.sent) != 1 {
			t.Errorf("disk full %v: the same notice was shown %d times in 5 minutes, want 1", full, len(e.sent))
		}
	}
}

// What a held-back notice announces must still be on the Today screen.
func TestR60BLateNoticeAgreesWithToday(t *testing.T) {
	for _, c := range []struct {
		name, deadline string
		wait           time.Duration
		failed         bool // held back by a missing permission, not by quiet hours
	}{
		{"control: deadline in a week, one night", "2026-12-23T20:59:59Z", 11 * time.Hour, false},
		{"control: no deadline, one night", "", 11 * time.Hour, false},
		{"deadline ended during the quiet hours", "2026-12-16T20:59:59Z", 19 * time.Hour, false},
		{"notifications allowed five weeks later", "", 35 * 24 * time.Hour, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := r60bReady(t, c.deadline)
			held := true
			if c.failed {
				e.notify = func(string, string) error {
					if held {
						return errR60B
					}
					return nil
				}
			} else {
				e.run.Quiet = func() bool { return held }
			}
			e.mustRun("tick")
			if e.stage("Backend Developer Intern") != StageRanked || len(e.sent) != 0 {
				t.Fatalf("setup: stage %s, sent %q", e.stage("Backend Developer Intern"), e.sent)
			}
			e.clock, held = e.clock.Add(c.wait), false
			e.mustRun("tick")
			td, err := BuildToday(ctx, e.st, e.prof, e.run.Status(ctx), e.clock)
			if err != nil {
				t.Fatal(err)
			}
			if len(e.sent) != td.MatchTotal {
				t.Errorf("notices %q, but Today lists %d suitable jobs", e.sent, td.MatchTotal)
			}
			if strings.HasPrefix(c.name, "control") && len(e.sent) != 1 {
				t.Errorf("control: %d notices, want 1", len(e.sent))
			}
		})
	}
}

type r60bErr string

func (e r60bErr) Error() string { return string(e) }

const errR60B = r60bErr("notifications are not allowed")

var _ = model.TimeFormat
