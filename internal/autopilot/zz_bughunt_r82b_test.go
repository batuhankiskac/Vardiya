package autopilot

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// Control (passes): the limit starts anew at local midnight, a refund after it goes to the
// day the calls were taken from, and a zone change never grants more than the limit a day.
func TestR82BMidnight(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	old := Zone
	defer func() { Zone = old }()
	Zone = time.FixedZone("TR", 3*3600)
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 20, 59, 59, 0, time.UTC)
	b := &Budget{DB: st.DB(), Now: func() time.Time { return now }}
	r, err := b.Reserve(ctx, ClassExtract, 50, 40)
	if err != nil || r.Granted != 40 || r.Day != "2026-12-28" {
		t.Fatal(r, err)
	}
	if again, _ := b.Reserve(ctx, ClassExtract, 1, 40); again.Granted != 0 {
		t.Error("above the limit", again)
	}
	now = now.Add(time.Second)
	if next, _ := b.Reserve(ctx, ClassExtract, 10, 40); next.Granted != 10 || next.Day != "2026-12-29" {
		t.Error("after midnight", next)
	}
	if err := b.Release(ctx, r, 5); err != nil {
		t.Fatal(err)
	}
	for day, want := range map[time.Time]int{now.Add(-time.Second): 35, now: 10} {
		if n, _ := b.Used(ctx, ClassExtract, day); n != want {
			t.Errorf("%s: %d used, want %d", DayKey(day), n, want)
		}
	}
	// Flown west: it is the 28th again, whose budget is nearly used.
	Zone = time.FixedZone("NY", -5*3600)
	if w, _ := b.Reserve(ctx, ClassExtract, 40, 40); w.Granted != 5 || w.Day != "2026-12-28" {
		t.Error("west", w)
	}
}
