package programs

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// "Remind me N days before it opens" is one notice, also when N is above 60:
// the record of a shown notice is dropped after 60 days.
func TestR56BLongLeadIsAnnouncedOnce(t *testing.T) {
	for _, lead := range []int{14, 45, 90, 120} { // 14 and 45 are controls
		ctx := context.Background()
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		now := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
		r := &Repo{DB: st.DB()}
		id, err := r.Add(ctx, Program{Key: "k", Company: "Acme", Name: "Staj", Type: TypeSummer, Source: SourceUser}, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.SetWindow(ctx, id, Window{Year: 2026, Open: "2026-07-01", Close: "2026-07-31"}); err != nil {
			t.Fatal(err)
		}
		if err := r.Track(ctx, id, lead, now); err != nil {
			t.Fatal(err)
		}
		var sent []string
		c := &Checker{Repo: r, Notified: st.Notified, MarkNotified: st.MarkNotified, Now: func() time.Time { return now },
			Send: func(n tracker.Notice) error { sent = append(sent, now.Format("2006-01-02 ")+n.Key); return nil }}
		for now.Before(time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)) {
			if _, err := c.SendReminders(ctx); err != nil {
				t.Fatal(err)
			}
			// some other reminder is shown now and then
			if err := st.MarkNotified(ctx, "remind:deadline:1:"+now.Format("2006-01-02")+":1 gün", now); err != nil {
				t.Fatal(err)
			}
			now = now.AddDate(0, 0, 1)
		}
		if len(sent) != 1 {
			t.Errorf("lead %d days: %d notices for one opening: %v", lead, len(sent), sent)
		}
		st.Close()
	}
}
