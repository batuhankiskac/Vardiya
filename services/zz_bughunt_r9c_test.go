package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r9cKeys struct {
	llm.MemoryKeys
	onDelete func()
}

func (k *r9cKeys) Delete(id string) error {
	if k.onDelete != nil {
		k.onDelete()
	}
	return k.MemoryKeys.Delete(id)
}

type r9cProv struct{ key string }

func (r9cProv) ID() string         { return "p" }
func (r9cProv) Kind() llm.Kind     { return llm.KindOpenAI }
func (r9cProv) NativeSchema() bool { return true }
func (r9cProv) Complete(context.Context, llm.Request) (llm.Response, error) {
	return llm.Response{Text: "OK"}, nil
}
func (r9cProv) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}

// A background call that arrives while the keychain deletes the key.
func TestBughuntR9CClearedKeyStaysInUse(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	keys := &r9cKeys{}
	m := llm.NewManager(llm.NewDeps(st), keys)
	m.Factory = func(_ model.ProviderConfig, key string) (llm.Provider, error) { return r9cProv{key}, nil }
	s := NewSettingsService(st, m)
	cfg, err := s.SaveProvider(ctx, model.ProviderConfig{Name: "x", Kind: "openai", BaseURL: "https://example.com"}, "old-key")
	if err != nil {
		t.Fatal(err)
	}
	keys.onDelete = func() { _, _ = m.Provider(ctx, cfg.ID) }
	if err := s.ClearAPIKey(ctx, cfg.ID); err != nil {
		t.Fatal(err)
	}
	p, err := m.Provider(ctx, cfg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if k := p.(r9cProv).key; k != "" {
		t.Errorf("key was cleared but the manager still calls the provider with %q", k)
	}
}

func TestBughuntR9CSavedViewHomeCountry(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{{Source: model.ATSRemotive, SourceID: "1", URL: "https://example.com/1", Title: "Dev", Company: "Acme", CompanySlug: "remotive",
		LocationText: "Remote - Germany", Country: "DE", Remote: model.RemoteRemote, EmploymentType: model.EmploymentFullTime, CanonicalKey: "a"}}); err != nil {
		t.Fatal(err)
	}
	st.HomeCountry = func() string { return "DE" } // main.go: from the profile
	jobs := NewJobService(st)
	jobs.Profile = func() (*profile.Profile, error) {
		return &profile.Profile{Basics: profile.Basics{Country: "DE"}}, nil
	}
	f := model.JobFilter{Places: []string{"remote"}}
	list, err := jobs.ListJobs(ctx, f, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewSavedSearchService(st).Create(ctx, "Remote", f)
	if err != nil {
		t.Fatal(err)
	}
	if v.Total != list.Total {
		t.Errorf("profile country DE: the inbox lists %d job(s), the saved view with the same filter counts %d", list.Total, v.Total)
	}
}
