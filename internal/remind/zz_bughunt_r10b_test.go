package remind

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Sends each reminder at most once": the notified table drops keys after 60
// days, but an unanswered application stays a follow-up candidate for good.
func TestBughuntR10BFollowUpIsNotRepeated(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mk := func(id string) int64 {
		ids, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{{CanonicalKey: id, Source: model.ATSLever, SourceID: id, URL: "https://example.com/" + id, Title: id, Company: "Acme", CompanySlug: "acme"}})
		if err != nil {
			t.Fatal(err)
		}
		return ids[0]
	}
	id := mk("Accountant")
	if err := st.SetUserState(ctx, id, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	applied := time.Now()
	at := applied
	got := map[string]int{}
	s := &Scheduler{Store: st, Now: func() time.Time { return at },
		Config: func(context.Context) Config { c := DefaultConfig(); c.QuietOn = false; return c },
		Send:   func(c Candidate) error { got[c.Key]++; return nil }}
	tick := func() {
		if _, _, err := s.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	at = applied.AddDate(0, 0, 15)
	tick()
	tick()
	// Two months later an interview for another job is announced.
	other := mk("Nurse")
	at = applied.AddDate(0, 0, 80)
	if err := st.SaveTracking(ctx, other, model.TrackingUpdate{NextAction: "Interview", NextActionAt: model.FormatTime(at.Add(3 * time.Hour))}); err != nil {
		t.Fatal(err)
	}
	tick()
	tick()
	for k, n := range got {
		if n > 1 {
			t.Errorf("reminder %q sent %d times", k, n)
		}
	}
}
