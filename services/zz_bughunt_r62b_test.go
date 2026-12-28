package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

// A calendar shows the title of an entry. An estimated date of a programme must say
// there that it is one; a stated date must not.
func TestR62BCalendarTitleSaysEstimated(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	repo := &programs.Repo{DB: st.DB()}
	add := func(name string, month int) int64 {
		id, err := repo.Add(ctx, programs.Program{Key: name, Company: "Globex", Name: name, Type: programs.TypeSummer, Source: programs.SourceUser, StartMonth: month}, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Track(ctx, id, 14, now); err != nil {
			t.Fatal(err)
		}
		return id
	}
	add("Tahmin", int(now.AddDate(0, 3, 0).Month()))
	id := add("Kesin", 0)
	open := now.AddDate(0, 0, 7)
	if err := repo.SetWindow(ctx, id, programs.Window{Year: open.Year(), Open: open.Format(programs.DateLayout), Close: now.AddDate(0, 0, 14).Format(programs.DateLayout)}); err != nil {
		t.Fatal(err)
	}
	events, err := NewTrackerService(st).calendarEvents(ctx)
	if err != nil || len(events) != 4 {
		t.Fatalf("%v %+v", err, events)
	}
	for _, e := range events {
		want := strings.Contains(e.Summary, "Tahmin")
		if got := strings.Contains(e.Summary, "tahmini"); got != want {
			t.Errorf("title %q on %s, marked as estimated = %v, want %v\n%s", e.Summary, e.Start.Format("2006-01-02"), got, want, tracker.BuildICS([]tracker.CalendarEvent{e}, now))
		}
	}
}
