package collect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// fakeSource returns canned listings per board; boards map to an error or
// a job list. It can block to test ErrBusy.
type fakeSource struct {
	mu     sync.Mutex
	boards map[string][]sources.RawJob
	errs   map[string]error
	block  chan struct{}
	calls  atomic.Int32
}

func (f *fakeSource) ATS() model.ATS { return model.ATSLever }

func (f *fakeSource) Fetch(ctx context.Context, _ sources.Doer, req sources.Request) (sources.Result, error) {
	f.calls.Add(1)
	if f.block != nil {
		<-f.block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.errs[req.Company.Board]; err != nil {
		return sources.Result{}, err
	}
	return sources.Result{Jobs: append([]sources.RawJob(nil), f.boards[req.Company.Board]...), ETag: `"e"`}, nil
}

func setup(t *testing.T, fs *fakeSource, companies []model.Company, emit func(model.FetchProgress)) (*Collector, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SyncCompanies(context.Background(), companies); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	c := New(st, sources.Registry{model.ATSLever: fs}, Options{
		Workers: 3, Client: http.DefaultClient, Emit: emit,
		Now: func() time.Time { mu.Lock(); defer mu.Unlock(); clock = clock.Add(time.Second); return clock },
	})
	return c, st
}

func raw(id, title, loc string) sources.RawJob {
	return sources.RawJob{SourceID: id, URL: "https://jobs.lever.co/x/" + id, Title: title, LocationText: loc}
}

func TestFetchAllEndToEnd(t *testing.T) {
	fs := &fakeSource{
		boards: map[string][]sources.RawJob{
			"a": {raw("1", "Software Engineering Intern", "Istanbul, Turkey"), raw("2", "Backend Engineer", "Berlin"), raw("3", "Backend Engineer ", "berlin")},
			"b": {raw("10", "Yazılım Stajyeri", "İstanbul"), raw("11", "Sales Lead", "London")},
		},
		errs: map[string]error{"broken": errors.New("HTTP 500")},
	}
	companies := []model.Company{
		{Slug: "a", Name: "A", ATS: model.ATSLever, Board: "a"},
		{Slug: "b", Name: "B", ATS: model.ATSLever, Board: "b", Countries: []string{"TR"}},
		{Slug: "broken", Name: "Broken", ATS: model.ATSLever, Board: "broken"},
		{Slug: "noats", Name: "NoATS", ATS: "unknown", Board: "x"},
	}
	var events []model.FetchProgress
	var emu sync.Mutex
	c, st := setup(t, fs, companies, func(p model.FetchProgress) { emu.Lock(); events = append(events, p); emu.Unlock() })

	p, err := c.FetchAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Running || p.Total != 4 || p.Done != 4 || p.Failed != 2 || p.JobsSeen != 5 || p.NewJobs != 3 {
		t.Errorf("progress: %+v", p)
	}
	if len(events) != 6 || !events[0].Running || events[len(events)-1].Running {
		t.Errorf("events: %d (first running=%v)", len(events), events[0].Running)
	}

	ctx := context.Background()
	stats, _ := st.Stats(ctx)
	// a: intern + backend (2 postings merged); b: only the Turkey job kept.
	if stats.Open != 3 || stats.Internships != 2 || stats.Turkey != 2 {
		t.Errorf("stats: %+v", stats)
	}
	statuses, _ := st.SourceStatuses(ctx)
	byslug := map[string]model.SourceStatus{}
	for _, s := range statuses {
		byslug[s.Company.Slug] = s
	}
	if byslug["broken"].LastError != "HTTP 500" || byslug["a"].LastError != "" || byslug["a"].JobCount != 2 || byslug["a"].LastSuccessAt == "" {
		t.Errorf("statuses: %+v", statuses)
	}
	if byslug["noats"].LastError == "" {
		t.Error("company without adapter should record an error")
	}

	// Board a drops the intern posting -> closed after the next full fetch.
	fs.mu.Lock()
	fs.boards["a"] = fs.boards["a"][1:]
	fs.mu.Unlock()
	if _, err := c.FetchCompanies(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	stats, _ = st.Stats(ctx)
	if stats.Open != 2 || stats.Jobs != 3 {
		t.Errorf("after close: %+v", stats)
	}
	// A failing fetch must not close anything.
	fs.mu.Lock()
	fs.errs["a"] = errors.New("timeout")
	fs.mu.Unlock()
	c.FetchCompanies(ctx, "a")
	stats2, _ := st.Stats(ctx)
	if stats2 != stats {
		t.Errorf("failed fetch changed jobs: %+v -> %+v", stats, stats2)
	}
	if _, err := c.FetchCompanies(ctx, "missing"); err == nil {
		t.Error("unknown company should error")
	}
}

func TestFetchBusy(t *testing.T) {
	fs := &fakeSource{boards: map[string][]sources.RawJob{}, block: make(chan struct{})}
	c, _ := setup(t, fs, []model.Company{{Slug: "a", Name: "A", ATS: model.ATSLever, Board: "a"}}, nil)
	done := make(chan error)
	go func() { _, err := c.FetchAll(context.Background()); done <- err }()
	for fs.calls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	if _, err := c.FetchAll(context.Background()); !errors.Is(err, ErrBusy) {
		t.Errorf("second run: %v, want ErrBusy", err)
	}
	close(fs.block)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := c.FetchAll(context.Background()); err != nil {
		t.Errorf("run after finish: %v", err)
	}
}

func TestHostLimiterSpacing(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := NewHostLimiter(time.Second, map[string]time.Duration{"slow": 3 * time.Second})
	l.nowFunc = func() time.Time { return now }
	if d := l.Reserve("a"); d != 0 {
		t.Errorf("first = %v", d)
	}
	if d := l.Reserve("a"); d != time.Second {
		t.Errorf("second = %v", d)
	}
	if d := l.Reserve("a"); d != 2*time.Second {
		t.Errorf("third = %v", d)
	}
	if d := l.Reserve("b"); d != 0 {
		t.Errorf("other host = %v", d)
	}
	l.Reserve("slow")
	if d := l.Reserve("slow"); d != 3*time.Second {
		t.Errorf("per-host override = %v", d)
	}
	now = now.Add(10 * time.Second)
	if d := l.Reserve("a"); d != 0 {
		t.Errorf("after idle = %v", d)
	}
}

func TestPoliteClientSetsUserAgentAndWaits(t *testing.T) {
	var uas []string
	var times []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uas = append(uas, r.UserAgent())
		times = append(times, time.Now())
	}))
	defer srv.Close()
	c := &politeClient{http: srv.Client(), limiter: NewHostLimiter(150*time.Millisecond, nil), userAgent: UserAgent}
	for range 2 {
		req, _ := http.NewRequest("GET", srv.URL, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if uas[0] != UserAgent {
		t.Errorf("UA = %q", uas[0])
	}
	// Windows timers tick at ~15 ms, so leave slack below the 150 ms limit.
	if gap := times[1].Sub(times[0]); gap < 110*time.Millisecond {
		t.Errorf("requests not spaced: %v", gap)
	}
}

func TestPoliteClientRetriesOnceOn429(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	var slept []time.Duration
	l := NewHostLimiter(0, nil)
	l.sleepCtx = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
	c := &politeClient{http: srv.Client(), limiter: l, userAgent: UserAgent}
	req, _ := http.NewRequest("GET", srv.URL, nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || n != 2 {
		t.Errorf("status %d after %d requests", resp.StatusCode, n)
	}
	if len(slept) != 2 || slept[1] < 900*time.Millisecond {
		t.Errorf("did not back off by Retry-After: %v", slept)
	}
}

func TestPoliteClientGivesUpOnLongRetryAfter(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	l := NewHostLimiter(0, nil)
	l.sleepCtx = func(context.Context, time.Duration) error { return nil }
	c := &politeClient{http: srv.Client(), limiter: l, userAgent: UserAgent}
	req, _ := http.NewRequest("GET", srv.URL, nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 429 || n != 1 {
		t.Errorf("status %d after %d requests", resp.StatusCode, n)
	}
}
