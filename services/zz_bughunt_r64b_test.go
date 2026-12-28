package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Round 64, reviewer B: a programme whose page has already opened must not stand in
// the calendar as "opens on <a later, estimated day>". The reminder of that day is
// already left out (programs.SeenOpen).
func TestR64BCalendarOpeningAlreadySeen(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	for _, c := range []struct {
		name   string
		status string
		open   bool // the "opens" entry is expected
	}{
		{"its page opened two days ago", programs.StatusOpen, false},
		{"control: never checked", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			repo := &programs.Repo{DB: st.DB()}
			id, err := repo.Add(ctx, programs.Program{Key: "p", Company: "Globex", Name: "Yaz", Type: programs.TypeSummer, Source: programs.SourceUser, StartMonth: int(now.AddDate(0, 0, 40).Month())}, now)
			if err != nil {
				t.Fatal(err)
			}
			if err := repo.Track(ctx, id, 14, now); err != nil {
				t.Fatal(err)
			}
			if c.status != "" {
				if err := repo.RecordCheck(ctx, id, c.status, "https://g.example/apply", true, true, now.AddDate(0, 0, -2)); err != nil {
					t.Fatal(err)
				}
			}
			views, err := NewProgramsService(st, func() (*profile.Profile, error) { return &profile.Profile{}, nil }, nil).List(ctx)
			if err != nil || len(views) != 1 || views[0].OpenNow == c.open {
				t.Fatalf("setup: %v %+v", err, views)
			}
			events, err := NewTrackerService(st).calendarEvents(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var open, closing bool
			for _, e := range events {
				t.Log(e.Start.Format(time.DateOnly), e.Summary)
				open = open || strings.HasSuffix(e.UID, "-open@vardiya")
				closing = closing || strings.HasSuffix(e.UID, "-close@vardiya")
			}
			if open != c.open {
				t.Errorf("calendar says that applications open later = %v, want %v (the app shows open now = %v)", open, c.open, views[0].OpenNow)
			}
			if !closing {
				t.Error("the closing entry is missing")
			}
		})
	}
}
