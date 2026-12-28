package programs

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

func newRepo(t *testing.T) *Repo {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Repo{DB: st.DB()}
}

func TestSeedSyncKeepsTrackingAndUserWindows(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	seed, _ := Seed()
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	if err := r.SyncSeed(ctx, seed, now); err != nil {
		t.Fatal(err)
	}
	ps, _ := r.List(ctx)
	if len(ps) != len(seed) {
		t.Fatalf("got %d programs", len(ps))
	}
	id := ps[0].ID
	if err := r.Track(ctx, id, 21, now); err != nil {
		t.Fatal(err)
	}
	if err := r.SetWindow(ctx, id, Window{Year: 2026, Open: "2026-02-27", Close: "2026-03-31"}); err != nil {
		t.Fatal(err)
	}
	if err := r.SyncSeed(ctx, seed, now); err != nil { // restart
		t.Fatal(err)
	}
	p, _ := r.Get(ctx, id)
	if len(p.Windows) != 1 || p.Windows[0].Confidence != Verified || p.Windows[0].Source != "user" {
		t.Fatalf("user window lost: %+v", p.Windows)
	}
	tr, _ := r.Trackings(ctx)
	if tr[id].LeadDays != 21 {
		t.Fatalf("tracking lost: %+v", tr)
	}
	if err := r.Delete(ctx, id); err == nil {
		t.Fatal("seed rows must not be deletable")
	}
}

func TestAddUserProgramIsIdempotentAndDeletable(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	p := Program{Key: "user-x", Company: "X", Name: "Y", Type: TypeSummer, Source: SourceUser, Classes: []int{3}}
	a, err := r.Add(ctx, p, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := r.Add(ctx, p, time.Now())
	if a != b {
		t.Fatal("same key must return the same id")
	}
	if _, err := r.Add(ctx, Program{Key: "k", Company: "X", Name: "Y", Type: "bogus"}, time.Now()); err == nil {
		t.Fatal("bad type accepted")
	}
	if err := r.Delete(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Get(ctx, a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestSetWindowValidation(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	id, _ := r.Add(ctx, Program{Key: "k", Company: "X", Name: "Y", Type: TypeMT, Source: SourceUser}, time.Now())
	for _, w := range []Window{
		{Year: 2027, Open: "2027-13-01"},
		{Year: 2027, Open: "2027-03-10", Close: "2027-03-01"},
		{Year: 1, Open: "2027-03-10"},
	} {
		if err := r.SetWindow(ctx, id, w); err == nil {
			t.Errorf("accepted %+v", w)
		}
	}
}

type sink struct {
	mu   sync.Mutex
	sent []tracker.Notice
	done map[string]bool
}

func (s *sink) checker(r *Repo, page string, now time.Time) *Checker {
	s.done = map[string]bool{}
	return &Checker{
		Repo: r, Now: func() time.Time { return now },
		Fetch:        func(context.Context, string) (string, error) { return page, nil },
		Send:         func(n tracker.Notice) error { s.sent = append(s.sent, n); return nil },
		Notified:     func(_ context.Context, k string) (bool, error) { return s.done[k], nil },
		MarkNotified: func(_ context.Context, k string, _ time.Time) error { s.done[k] = true; return nil },
	}
}

func TestCheckerFlipsStatusAndNotifiesOnce(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	now := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	id, _ := r.Add(ctx, Program{Key: "k", Company: "ASELSAN", Name: "Yaz", Type: TypeSummer, URL: "https://www.youthall.com/p", Source: SourceUser}, now)
	if err := r.Track(ctx, id, 14, now); err != nil {
		t.Fatal(err)
	}
	s := &sink{}
	c := s.checker(r, fixture(t, "youthall_closed.html"), now)
	if n, err := c.Run(ctx); err != nil || n != 1 {
		t.Fatalf("run: %d %v", n, err)
	}
	if len(s.sent) != 0 {
		t.Fatalf("closed page must not notify: %+v", s.sent)
	}
	// Within the daily limit nothing is fetched again.
	c.Now = func() time.Time { return now.Add(2 * time.Hour) }
	if n, _ := c.Run(ctx); n != 0 {
		t.Fatalf("re-checked within a day: %d", n)
	}
	// Next day the page shows the apply button.
	c.Now = func() time.Time { return now.Add(24 * time.Hour) }
	c.Fetch = func(context.Context, string) (string, error) { return fixture(t, "youthall_open.html"), nil }
	if n, _ := c.Run(ctx); n != 1 {
		t.Fatalf("expected a check, got %d", n)
	}
	if len(s.sent) != 1 || s.sent[0].Title != "Başvurular açık" {
		t.Fatalf("sent: %+v", s.sent)
	}
	tr, _ := r.Trackings(ctx)
	if tr[id].Status != StatusOpen || !strings.Contains(tr[id].ApplyURL, "a-yetenek-3") || tr[id].ChangedAt == "" {
		t.Fatalf("tracking: %+v", tr[id])
	}
	// Two days later: still open, no second notification.
	c.Now = func() time.Time { return now.Add(48 * time.Hour) }
	c.Run(ctx)
	if len(s.sent) != 1 {
		t.Fatalf("duplicate notification: %+v", s.sent)
	}
}

func TestCheckerUnknownKeepsStatusAndFetchErrorSkips(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	now := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	id, _ := r.Add(ctx, Program{Key: "k", Company: "X", Name: "Y", Type: TypeSummer, URL: "https://x/p", Source: SourceUser}, now)
	r.Track(ctx, id, 14, now)
	r.RecordCheck(ctx, id, StatusOpen, "https://x/apply", true, true, now.Add(-48*time.Hour))
	s := &sink{}
	c := s.checker(r, "<html><body>no signal</body></html>", now)
	c.Run(ctx)
	tr, _ := r.Trackings(ctx)
	if tr[id].Status != StatusOpen {
		t.Fatalf("unknown page must keep the status: %+v", tr[id])
	}
	c.Now = func() time.Time { return now.Add(30 * time.Hour) }
	c.Fetch = func(context.Context, string) (string, error) { return "", errors.New("boom") }
	if n, err := c.Run(ctx); err != nil || n != 0 {
		t.Fatalf("fetch error must be skipped: %d %v", n, err)
	}
}

func TestSendRemindersDedupes(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	now := time.Date(2027, 2, 20, 9, 0, 0, 0, time.UTC)
	id, _ := r.Add(ctx, Program{Key: "k", Company: "X", Name: "Y", Type: TypeSummer, StartMonth: 3, Source: SourceUser}, now)
	r.Track(ctx, id, 14, now)
	s := &sink{}
	c := s.checker(r, "", now)
	if n, err := c.SendReminders(ctx); err != nil || n != 1 {
		t.Fatalf("first: %d %v", n, err)
	}
	if n, _ := c.SendReminders(ctx); n != 0 {
		t.Fatalf("second run repeated: %d", n)
	}
}
