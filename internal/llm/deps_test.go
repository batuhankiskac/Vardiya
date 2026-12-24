package llm

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The production adapter must keep satisfying the ports. This in-package test
// is the cycle-free home of the assert: store does not import llm, so package
// llm's test binary may import store (a store-side assert would need the
// forbidden store->llm import).
var _ Backend = (*store.Store)(nil)

// fakeBackend implements all four ports in memory. It is the proof that the
// Manager needs nothing but the ports: no store, no schema, no SQL.
type fakeBackend struct {
	mu        sync.Mutex
	providers map[string]model.ProviderConfig
	settings  map[string]string
	cache     map[string]string
	usage     []model.UsageRecord
}

func (f *fakeBackend) Provider(ctx context.Context, id string) (model.ProviderConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.providers[id]; ok {
		return p, nil
	}
	return model.ProviderConfig{}, model.ErrNotFound
}

func (f *fakeBackend) GetSetting(ctx context.Context, key string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if v, ok := f.settings[key]; ok {
		return v, nil
	}
	return "", model.ErrNoSetting
}

func (f *fakeBackend) SetSetting(ctx context.Context, key, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.settings[key] = value
	return nil
}

func (f *fakeBackend) CacheGet(ctx context.Context, key string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.cache[key]
	return v, ok, nil
}

func (f *fakeBackend) CachePut(ctx context.Context, key, task, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cache[key] = body
	return nil
}

func (f *fakeBackend) LogUsage(ctx context.Context, u model.UsageRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.usage = append(f.usage, u)
	return nil
}

// TestManager_RunsOnPortsAlone runs the full route+cache+usage path against
// nothing but the four ports.
func TestManager_RunsOnPortsAlone(t *testing.T) {
	b := &fakeBackend{
		providers: map[string]model.ProviderConfig{
			"p": {ID: "p", Name: "Fake", Kind: "openai", Preset: "openai", Model: "m"},
		},
		settings: map[string]string{},
		cache:    map[string]string{},
	}
	fp := &fakeProvider{id: "p", native: true, fn: func(int, Request) (Response, error) {
		return Response{Text: goodJSON, Model: "m"}, nil
	}}
	m := NewManager(NewDeps(b), &MemoryKeys{})
	m.Sleep = func(context.Context, time.Duration) error { return nil }
	m.Factory = func(model.ProviderConfig, string) (Provider, error) { return fp, nil }
	ctx := context.Background()
	if err := m.SetRoute(ctx, ClassBulk, Route{ProviderID: "p", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	req := Request{User: "job text", Schema: json.RawMessage(testSchema)}
	r1, err := m.Run(ctx, structuredTask(), req)
	if err != nil || r1.Cached {
		t.Fatalf("first run: %+v %v", r1, err)
	}
	r2, err := m.Run(ctx, structuredTask(), req)
	if err != nil || !r2.Cached {
		t.Fatalf("second run must be a cache hit: %+v %v", r2, err)
	}
	if fp.calls != 1 {
		t.Errorf("provider called %d times, want 1", fp.calls)
	}
	b.mu.Lock()
	usage := append([]model.UsageRecord(nil), b.usage...)
	b.mu.Unlock()
	if len(usage) != 2 || !usage[1].CacheHit {
		t.Errorf("usage records = %+v, want one call + one cache hit", usage)
	}
	// Missing rows must surface the shared model sentinels (called without
	// holding b.mu: the ports take the lock themselves).
	if _, err := b.Provider(ctx, "nope"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("missing provider: %v", err)
	}
	if _, err := b.GetSetting(ctx, "routing.nope"); !errors.Is(err, model.ErrNoSetting) {
		t.Errorf("missing setting: %v", err)
	}
}
