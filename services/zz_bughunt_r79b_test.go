package services

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/qualityscan"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r79Board struct {
	jobs []sources.RawJob
	err  error
}

func (b *r79Board) ATS() model.ATS { return model.ATSGreenhouse }
func (b *r79Board) Fetch(context.Context, sources.Doer, sources.Request) (sources.Result, error) {
	return sources.Result{Jobs: b.jobs}, b.err
}

// The jobs of a source that is not read any more "stay" (dialog on removing it). One that
// carries a date is marked as old after 60 days; one without a date must not count as an
// open, current job for ever.
func TestR79BUndatedJobOfASourceNotReadAnyMore(t *testing.T) {
	ctx := t.Context()
	posted := model.FormatTime(time.Now().Add(-24 * time.Hour))
	for _, c := range []struct {
		name  string
		date  string
		then  func(t *testing.T, s *SourceService, b *r79Board, slug string)
		later int // days
		want  int // jobs in the inbox ("hide closed", "hide outdated")
	}{
		{"control: still read and still there", "", nil, 0, 1},
		{"control: still read, posting gone", "", func(_ *testing.T, _ *SourceService, b *r79Board, _ string) { b.jobs = nil }, 0, 0},
		{"control: removed, dated, 200 days later", posted, r79Remove, 200, 0},
		{"control: switched off, dated, 200 days later", posted, r79Off, 200, 0},
		{"control: removed yesterday, undated", "", r79Remove, 1, 1},
		{"removed, undated, 200 days later", "", r79Remove, 200, 0},
		{"switched off, undated, 200 days later", "", r79Off, 200, 0},
		{"its board answers with an error since, undated, 200 days later", "", func(_ *testing.T, _ *SourceService, b *r79Board, _ string) { b.err = errors.New("404") }, 200, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			b := &r79Board{jobs: []sources.RawJob{{SourceID: "1", Title: "Nurse", LocationText: "Izmir, Turkey", URL: "https://boards.example/acme/1", PostedAt: c.date,
				DescriptionHTML: "<p>We look for a nurse with five years of work.</p>"}}}
			col := collect.New(st, sources.Registry{model.ATSGreenhouse: b}, collect.Options{})
			s := NewSourceService(st, col, nil)
			slug, err := s.AddCompany(ctx, "Acme", model.ATSGreenhouse, "acme", "")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
			if c.then != nil {
				c.then(t, s, b, slug)
			}
			_, _ = col.FetchAll(ctx)
			if _, err := qualityscan.Run(ctx, st, time.Now().AddDate(0, 0, c.later)); err != nil {
				t.Fatal(err)
			}
			l, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true, HideStale: true}, model.Page{})
			if err != nil {
				t.Fatal(err)
			}
			if l.Total != c.want {
				t.Errorf("%d jobs in the inbox, want %d: last seen %d days ago", l.Total, c.want, c.later)
				for _, j := range l.Items {
					t.Logf("%s: closed %v, flags %v", j.Title, j.Closed, j.Flags)
				}
			}
		})
	}
}

func r79Remove(t *testing.T, s *SourceService, _ *r79Board, slug string) {
	if err := s.RemoveCompany(t.Context(), slug); err != nil {
		t.Fatal(err)
	}
}

func r79Off(t *testing.T, s *SourceService, _ *r79Board, slug string) {
	if err := s.SetSourceEnabled(t.Context(), slug, false); err != nil {
		t.Fatal(err)
	}
}

// r79Keys is a keychain that takes a moment (macOS asks for the password first).
type r79Keys struct {
	mu    sync.Mutex
	m     map[string]string
	onSet func()
	fail  bool
}

func (k *r79Keys) Get(id string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if v, ok := k.m[id]; ok {
		return v, nil
	}
	return "", llm.ErrNoKey
}
func (k *r79Keys) Set(id, v string) error {
	if k.onSet != nil {
		k.onSet()
	}
	if k.fail {
		return errors.New("the user refused")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[id] = v
	return nil
}
func (k *r79Keys) Delete(id string) error { delete(k.m, id); return nil }

type r79Provider struct{}

func (r79Provider) ID() string         { return "p" }
func (r79Provider) Kind() llm.Kind     { return llm.KindOpenAI }
func (r79Provider) NativeSchema() bool { return true }
func (r79Provider) Complete(context.Context, llm.Request) (llm.Response, error) {
	return llm.Response{Text: "OK"}, nil
}
func (r79Provider) Embed(context.Context, string, []string) ([][]float32, error) { return nil, nil }

// The key of one server goes to no other (SEC-7), also for a call of a background run that
// starts while Settings is storing the new address and its key.
func TestR79BOldKeyDuringProviderReplacement(t *testing.T) {
	ctx := t.Context()
	for _, c := range []struct {
		name   string
		called bool // the provider was used before, so its instance is cached
		during bool // a background call falls into the save
	}{
		{"control: no call during the save", false, false},
		{"control: provider in use already", true, true},
		{"first call since the start", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			keys := &r79Keys{m: map[string]string{"p": "key-of-A"}}
			m := llm.NewManager(llm.NewDeps(st), keys)
			used := map[string]string{} // address -> key it was built with
			m.Factory = func(cfg model.ProviderConfig, key string) (llm.Provider, error) {
				if used[cfg.BaseURL] == "" {
					used[cfg.BaseURL] = key
				}
				return r79Provider{}, nil
			}
			cfg := model.ProviderConfig{ID: "p", Name: "P", Kind: string(llm.KindOpenAI), BaseURL: "https://a.example/v1", Model: "m"}
			if err := st.SaveProvider(ctx, cfg); err != nil {
				t.Fatal(err)
			}
			call := func() {
				_, _ = m.RunOn(ctx, "p", llm.Task{Name: "extract", Class: llm.ClassBulk, NoCache: true}, llm.Request{User: "x", Model: "m"})
			}
			if c.called {
				call()
			}
			if c.during {
				keys.onSet = call
			}
			cfg.BaseURL = "https://b.example/v1"
			if _, err := NewSettingsService(st, m).SaveProvider(ctx, cfg, "key-of-B"); err != nil {
				t.Fatal(err)
			}
			call()
			if got := used["https://b.example/v1"]; got != "key-of-B" {
				t.Errorf("the new server was sent %q", got)
			}
		})
	}
}

type r79Server struct {
	r79Provider
	from  string
	calls *int
}

func (p r79Server) Complete(context.Context, llm.Request) (llm.Response, error) {
	*p.calls++
	return llm.Response{Text: p.from}, nil
}

// What a change of the provider keeps of the answers paid before.
func TestR79BCachedAnswerOfTheReplacedServer(t *testing.T) {
	ctx := t.Context()
	for _, c := range []struct {
		name   string
		change func(*model.ProviderConfig)
		want   string
		calls  int
	}{
		{"control: nothing changed, paid once", func(*model.ProviderConfig) {}, "https://a.example/v1", 1},
		{"control: only the name changed", func(p *model.ProviderConfig) { p.Name = "Other" }, "https://a.example/v1", 1},
		{"control: another model", func(p *model.ProviderConfig) { p.Model = "m2" }, "https://a.example/v1", 2},
		// DECISION (ledger R79B-4): the same model behind another address is not paid twice.
		{"another server", func(p *model.ProviderConfig) { p.BaseURL = "https://b.example/v1" }, "https://a.example/v1", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			calls := 0
			m := llm.NewManager(llm.NewDeps(st), &r79Keys{m: map[string]string{}})
			m.Factory = func(cfg model.ProviderConfig, _ string) (llm.Provider, error) {
				return r79Server{from: cfg.BaseURL, calls: &calls}, nil
			}
			s := NewSettingsService(st, m)
			cfg, err := s.SaveProvider(ctx, model.ProviderConfig{Name: "P", Kind: string(llm.KindOpenAI), BaseURL: "https://a.example/v1", Model: "m"}, "")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.SetRoute(ctx, llm.ClassBulk, cfg.ID, cfg.Model); err != nil {
				t.Fatal(err)
			}
			ask := func() string {
				r, err := m.Run(ctx, llm.Task{Name: "extract", Class: llm.ClassBulk}, llm.Request{User: "the same posting"})
				if err != nil {
					t.Fatal(err)
				}
				return r.Text
			}
			ask()
			c.change(&cfg)
			if _, err := s.SaveProvider(ctx, cfg, ""); err != nil {
				t.Fatal(err)
			}
			if got := ask(); got != c.want || calls != c.calls {
				t.Errorf("answer of %s after %d calls, want %s after %d", got, calls, c.want, c.calls)
			}
		})
	}
}
