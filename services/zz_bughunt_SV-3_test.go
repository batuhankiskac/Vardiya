package services

import (
	"context"
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// bughuntSV3Keys is a llm.KeyStore (the OS keychain seam) whose Set can be
// made to fail, simulating a keychain that is locked/unavailable mid-update.
type bughuntSV3Keys struct {
	llm.MemoryKeys
	failSet bool
}

func (k *bughuntSV3Keys) Set(id, key string) error {
	if k.failSet {
		return errors.New("keychain is locked")
	}
	return k.MemoryKeys.Set(id, key)
}

// bughuntSV3Provider records the config it was built from so the test can see
// which config the LLM manager is actually serving.
type bughuntSV3Provider struct{ cfg model.ProviderConfig }

func (p bughuntSV3Provider) ID() string         { return p.cfg.ID }
func (p bughuntSV3Provider) Kind() llm.Kind     { return llm.Kind(p.cfg.Kind) }
func (p bughuntSV3Provider) NativeSchema() bool { return false }
func (p bughuntSV3Provider) Complete(context.Context, llm.Request) (llm.Response, error) {
	return llm.Response{Text: "ok"}, nil
}
func (p bughuntSV3Provider) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, llm.ErrUnsupported
}

// SV-3 (services/settings.go:154-158) claims SaveProvider commits the provider
// row to the DB before writing the API key to the keychain, and on a keychain
// failure returns early without invalidating the LLM manager: the UI shows an
// error yet the new config is in the DB, the manager keeps serving the stale
// cached config, and a retry of the form creates a duplicate row.
//
// Correct behavior: a SaveProvider that returns an error leaves no partial
// state — the DB row is unchanged, the manager serves a config consistent
// with the DB, and retrying the same submission does not duplicate rows.
func TestBughuntSV3(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	keys := &bughuntSV3Keys{}
	m := llm.NewManager(llm.NewDeps(st), keys)
	s := NewSettingsService(st, m)

	base := model.ProviderConfig{Name: "Prov", Kind: string(llm.KindOpenAI), BaseURL: "https://api.example.com/v1", Model: "model-v1"}
	saved, err := s.SaveProvider(ctx, base, "key-v1")
	if err != nil {
		t.Fatalf("initial save: %v", err)
	}

	// Warm the manager cache with the v1 config.
	m.Factory = func(cfg model.ProviderConfig, apiKey string) (llm.Provider, error) {
		return bughuntSV3Provider{cfg: cfg}, nil
	}
	if _, err := m.Provider(ctx, saved.ID); err != nil {
		t.Fatalf("warm cache: %v", err)
	}

	// Keychain writes now fail (e.g. locked during an OS update).
	keys.failSet = true
	updated := saved
	updated.Model = "model-v2"
	if _, err := s.SaveProvider(ctx, updated, "key-v2"); err == nil {
		t.Fatal("expected the keychain failure to be returned")
	}

	// Correct behavior: the failed save leaves no partial state in the DB.
	got, err := st.Provider(ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "model-v1" {
		t.Errorf("failed SaveProvider left the new config committed in the DB: model=%q, want %q (the UI showed an error)", got.Model, "model-v1")
	}
	// The manager must not serve a config that disagrees with the DB.
	p, err := m.Provider(ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	served := p.(bughuntSV3Provider).cfg.Model
	if served != got.Model {
		t.Errorf("manager serves model=%q while the DB holds model=%q (Invalidate skipped on the keychain error path)", served, got.Model)
	}

	// A retry of the same form submission (empty ID) after a failed save must
	// not create a duplicate row.
	before, err := st.Providers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveProvider(ctx, base, "key-v3"); err == nil {
		t.Fatal("expected the keychain failure to be returned")
	}
	after, err := st.Providers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("retrying a failed SaveProvider created a duplicate row: %d -> %d providers", len(before), len(after))
	}
}
