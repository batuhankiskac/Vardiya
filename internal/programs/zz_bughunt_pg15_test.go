package programs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// PG-15 (owner decision: announce EVERY opening): a tracked program that opens
// a second time in the same calendar year must produce its own notification.
// The old dedup key "program:live:<id>:<year>" silenced the second opening;
// keys now embed the opening day, so each opening is announced exactly once
// however often it is re-checked, and a failed send is retried under the same
// key.
func TestPG15SecondOpeningInSameYearIsAnnounced(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	repo := &Repo{DB: st.DB()}
	now := time.Date(2027, 3, 1, 9, 0, 0, 0, time.FixedZone("TRT", 3*3600))
	id, err := repo.Add(ctx, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, URL: "https://example.com/p", Source: SourceUser}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Track(ctx, id, 14, now); err != nil {
		t.Fatal(err)
	}
	page := `<p>Başvurular sona erdi.</p>`
	failSend := false
	var sent []tracker.Notice
	c := &Checker{Repo: repo, Notified: st.Notified, MarkNotified: st.MarkNotified,
		Fetch: func(context.Context, string) (string, error) { return page, nil },
		Send: func(n tracker.Notice) error {
			if failSend {
				return errors.New("no permission")
			}
			sent = append(sent, n)
			return nil
		},
		Now: func() time.Time { return now }}
	step := func() { // one daily check, then the clock moves a day on
		t.Helper()
		if _, err := c.Run(ctx); err != nil {
			t.Fatal(err)
		}
		now = now.AddDate(0, 0, 1)
	}
	until := func(d time.Time) {
		t.Helper()
		for now.Before(d) {
			step()
		}
	}
	live := func() []string {
		var keys []string
		for _, n := range sent {
			if strings.HasPrefix(n.Key, "program:live:") {
				keys = append(keys, n.Key)
			}
		}
		return keys
	}

	step() // Mar 1: closed page, no notice.
	if len(sent) != 0 {
		t.Fatalf("closed page notified: %v", sent)
	}

	// First opening: March 2.
	page = `<a href="/apply">Başvur</a>`
	step()
	if keys := live(); len(keys) != 1 || !strings.HasSuffix(keys[0], "2027-03-02") {
		t.Fatalf("first opening: live notices %v, want exactly one keyed 2027-03-02", keys)
	}
	// Re-checks of the same opening never notify again.
	until(time.Date(2027, 3, 6, 0, 0, 0, 0, now.Location()))
	if keys := live(); len(keys) != 1 {
		t.Fatalf("the same opening was announced again: %v", keys)
	}

	// The window closes, then a SECOND opening follows in the same year.
	page = `<p>Başvurular sona erdi.</p>`
	until(time.Date(2027, 3, 20, 0, 0, 0, 0, now.Location()))
	page = `<a href="/apply">Başvur</a>`
	failSend = true // the first attempt fails; the retry must deliver it once
	step()          // Mar 20: the flip is seen, the send fails, nothing is marked
	failSend = false
	step() // Mar 21: the retry delivers the second opening's notice
	keys := live()
	if len(keys) != 2 {
		t.Fatalf("second opening in the same year produced %d live notices, want 2: %v", len(keys), keys)
	}
	if keys[0] == keys[1] {
		t.Fatalf("both openings share one dedup key %q; the second opening cannot be told apart", keys[0])
	}
	if !strings.HasSuffix(keys[1], "2027-03-20") {
		t.Errorf("second opening key %q does not embed its own day (2027-03-20)", keys[1])
	}
	// Still open: no third notice, from the daily check or the reminders path.
	until(time.Date(2027, 3, 24, 0, 0, 0, 0, now.Location()))
	if _, err := c.SendReminders(ctx); err != nil {
		t.Fatal(err)
	}
	if keys := live(); len(keys) != 2 {
		t.Fatalf("an opening was announced again after re-checks: %v", keys)
	}
}
