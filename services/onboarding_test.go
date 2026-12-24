package services

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// rerankProv answers every rerank with a small rubric and counts calls.
type rerankProv struct{ calls atomic.Int32 }

func (f *rerankProv) ID() string         { return "fake" }
func (f *rerankProv) Kind() llm.Kind     { return llm.KindOpenAI }
func (f *rerankProv) NativeSchema() bool { return true }
func (f *rerankProv) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}
func (f *rerankProv) Complete(context.Context, llm.Request) (llm.Response, error) {
	f.calls.Add(1)
	return llm.Response{Text: `{"requirements":[{"text":"Go","weight":"must","weight_source":"stated","status":"unknown","fact_ids":[],"note":"-"}],"verdict_tr":"Olabilir.","gaps":[]}`,
		Provider: "fake", Model: "fake-1"}, nil
}

// The topN override caps the provider reranks of one StartUnscoredTop run,
// independent of Settings.TopN (40 by default).
func TestStartUnscoredTopLimitsReranks(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := profile.File{Path: filepath.Join(dir, profile.FileName)}
	prof, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Save(prof); err != nil {
		t.Fatal(err)
	}
	prov := &rerankProv{}
	if err := st.SaveProvider(ctx, model.ProviderConfig{ID: "fake", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	mgr := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	mgr.Sleep = func(context.Context, time.Duration) error { return nil }
	mgr.Factory = func(model.ProviderConfig, string) (llm.Provider, error) { return prov, nil }
	if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: "fake", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	var jobs []model.Job
	for i := range 8 {
		title := fmt.Sprintf("Go Backend Intern %d", i)
		jobs = append(jobs, model.Job{CanonicalKey: "co|" + title, Source: model.ATSLever, SourceID: title, URL: "https://x/" + title,
			Title: title, Company: "Co", CompanySlug: "co", City: "İstanbul", Country: "TR", LocationText: "İstanbul", Remote: model.RemoteOnsite,
			EmploymentType: model.EmploymentInternship, RoleCategory: "software", DescriptionText: "Go ve PostgreSQL ile backend stajyeri aranıyor.",
			Postings: []model.Posting{{Source: model.ATSLever, SourceID: title, URL: "https://x/" + title}}})
	}
	if _, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), jobs); err != nil {
		t.Fatal(err)
	}
	eng := match.NewEngine(st, mgr, f.Load)
	eng.Workers = 1
	svc := NewMatchService(eng, st, f)

	n, err := svc.StartUnscoredTop(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no eligible jobs: the fixture no longer passes the example profile's hard filters")
	}
	waitIdle(t, eng)
	if got := prov.calls.Load(); got != 3 {
		t.Fatalf("reranks = %d, want 3 (eligible %d)", got, n)
	}
	if p := eng.Progress(); p.ToRerank != 3 {
		t.Fatalf("toRerank = %d, want 3", p.ToRerank)
	}
}

func waitIdle(t *testing.T, e *match.Engine) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for e.Active() {
		if time.Now().After(deadline) {
			t.Fatal("matching did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// fakeFirstJobs records what the orchestrator did.
type fakeFirstJobs struct {
	mu          sync.Mutex
	fetching    chan struct{} // open while a fetch started elsewhere runs
	scoring     bool
	last        time.Time
	fullFetches int
	packFetches int
	scoreCalls  int
	busyFor     int // startScoring answers ErrBusy this many times
	topN        int
	scoreErr    error
}

func (f *fakeFirstJobs) deps() firstJobsDeps {
	return firstJobsDeps{
		activeFetch:   func() <-chan struct{} { f.mu.Lock(); defer f.mu.Unlock(); return f.fetching },
		lastFullFetch: func(context.Context) time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.last },
		startFullFetch: func(context.Context) (<-chan struct{}, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.fetching != nil {
				return nil, ErrFetchRunning
			}
			f.fullFetches++
			done := make(chan struct{})
			close(done)
			return done, nil
		},
		fetchNewPackSources: func(context.Context) (<-chan struct{}, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.packFetches++
			return nil, nil
		},
		startScoring: func(_ context.Context, topN int) (int, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.scoreCalls++
			if f.busyFor > 0 {
				f.busyFor--
				return 0, match.ErrBusy
			}
			if f.scoreErr != nil {
				return 0, f.scoreErr
			}
			f.topN = topN
			f.scoring = true
			return 42, nil
		},
		scoringActive:  func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.scoring },
		cancelScoring:  func() { f.mu.Lock(); f.scoring = false; f.mu.Unlock() },
		scoringSummary: func() string { return "10 puanlandı" },
	}
}

func (f *fakeFirstJobs) set(fn func()) { f.mu.Lock(); fn(); f.mu.Unlock() }

func waitPhase(t *testing.T, s *OnboardingService, want string) FirstJobsStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := s.FirstJobs()
		if st.Phase == want {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("phase = %q (%+v), want %q", st.Phase, st, want)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func newTestOnboarding(f *fakeFirstJobs) *OnboardingService {
	return &OnboardingService{deps: f.deps(), poll: time.Millisecond}
}

// A fetch already running (the first-launch fetch) is waited for, never
// doubled; then only the pack delta is fetched and scoring starts.
func TestFirstJobsWaitsForRunningFetch(t *testing.T) {
	f := &fakeFirstJobs{fetching: make(chan struct{})}
	s := newTestOnboarding(f)
	if err := s.StartFirstJobs(10); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		st := s.FirstJobs()
		if st.Phase != "fetch" || time.Now().After(deadline) {
			t.Fatalf("status while fetch runs = %+v", st)
		}
		if st.WaitingFetch {
			break
		}
	}
	f.set(func() { close(f.fetching); f.fetching = nil })
	st := waitPhase(t, s, "score")
	if st.Scoring != 42 && st.Scoring != 0 {
		t.Fatalf("scoring = %d", st.Scoring)
	}
	f.set(func() { f.scoring = false })
	st = waitPhase(t, s, "done")
	if st.Active || st.Message != "10 puanlandı" {
		t.Fatalf("done = %+v", st)
	}
	if f.fullFetches != 0 || f.packFetches != 1 || f.topN != 10 {
		t.Fatalf("full=%d pack=%d topN=%d", f.fullFetches, f.packFetches, f.topN)
	}
}

// A fresh full fetch is reused: scoring only.
func TestFirstJobsReusesFreshFetch(t *testing.T) {
	f := &fakeFirstJobs{last: time.Now().Add(-time.Hour)}
	s := newTestOnboarding(f)
	_ = s.StartFirstJobs(10)
	waitPhase(t, s, "score")
	f.set(func() { f.scoring = false })
	waitPhase(t, s, "done")
	if f.fullFetches != 0 || f.packFetches != 1 {
		t.Fatalf("full=%d pack=%d", f.fullFetches, f.packFetches)
	}
}

// No fetch yet: fetch everything, then score; a busy engine is queued behind.
func TestFirstJobsFetchesThenQueuesBehindBusyEngine(t *testing.T) {
	f := &fakeFirstJobs{busyFor: 2}
	s := newTestOnboarding(f)
	_ = s.StartFirstJobs(10)
	st := waitPhase(t, s, "score")
	_ = st
	f.set(func() { f.scoring = false })
	waitPhase(t, s, "done")
	if f.fullFetches != 1 || f.packFetches != 0 || f.scoreCalls != 3 {
		t.Fatalf("full=%d pack=%d scoreCalls=%d", f.fullFetches, f.packFetches, f.scoreCalls)
	}
}

// topN 0 only fetches; nothing to score ends "done" with a message.
func TestFirstJobsFetchOnlyAndNothingToScore(t *testing.T) {
	f := &fakeFirstJobs{}
	s := newTestOnboarding(f)
	_ = s.StartFirstJobs(0)
	if st := waitPhase(t, s, "done"); f.scoreCalls != 0 || st.TopN != 0 {
		t.Fatalf("fetch-only scored: %+v calls=%d", st, f.scoreCalls)
	}
	f = &fakeFirstJobs{scoreErr: ErrNoUnscored, last: time.Now()}
	s = newTestOnboarding(f)
	_ = s.StartFirstJobs(10)
	if st := waitPhase(t, s, "done"); !strings.Contains(st.Message, "bulunamadı") {
		t.Fatalf("no-unscored = %+v", st)
	}
}

// Cancel during scoring stops the scoring run this orchestrator started.
func TestFirstJobsCancel(t *testing.T) {
	f := &fakeFirstJobs{last: time.Now()}
	s := newTestOnboarding(f)
	_ = s.StartFirstJobs(10)
	waitPhase(t, s, "score")
	for !f.scoringActiveNow() {
		time.Sleep(time.Millisecond)
	}
	s.CancelFirstJobs()
	waitPhase(t, s, "cancelled")
	if f.scoringActiveNow() {
		t.Fatal("scoring run still active after cancel")
	}
	// A second start while idle works again.
	if err := s.StartFirstJobs(10); err != nil || !s.FirstJobs().Active {
		t.Fatalf("restart: %v %+v", err, s.FirstJobs())
	}
	s.CancelFirstJobs()
	waitPhase(t, s, "cancelled")
}

func (f *fakeFirstJobs) scoringActiveNow() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.scoring }

func TestSuggestPrefs(t *testing.T) {
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	p := profile.New()
	p.Basics.City = "İzmir"
	p.Experience = []profile.Experience{
		{Company: "A", Role: "Muhasebe elemanı", Type: "full_time", Start: "2018-01", End: "2020-05"},
		{Company: "B", Role: "Muhasebe uzmanı", Type: "full_time", Start: "2020-06"},
		{Company: "C", Role: "muhasebe ELEMANI", Type: "part_time", Start: "2016-01", End: "2017-12"},
	}
	got := suggestPrefs(p, now)
	if got.CareerStage != profile.StageExperienced || strings.Join(got.TargetRoles, "|") != "Muhasebe uzmanı|Muhasebe elemanı" || strings.Join(got.Cities, "|") != "İzmir" {
		t.Fatalf("got %+v", got)
	}
	if e := suggestPrefs(profile.New(), now); e.CareerStage != "" || len(e.TargetRoles) != 0 || e.Cities == nil {
		t.Fatalf("empty = %+v", e)
	}
}
