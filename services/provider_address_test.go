package services

import (
	"context"
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A stored key is never sent to another server than the one it was entered for (SEC-7).
func TestStoredKeyStaysWithItsServer(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, kind, from, to, stored, entered string
		ok                                    bool
	}{
		{"other host", "openai", "https://api.good.test/v1", "https://other.test/v1", "old", "", false},
		{"https to http", "openai", "https://api.good.test/v1", "http://api.good.test/v1", "old", "", false},
		{"other port", "openai", "https://api.good.test/v1", "https://api.good.test:8443/v1", "old", "", false},
		{"user info", "openai", "https://api.good.test/v1", "https://api.good.test@other.test/v1", "old", "", false},
		{"anthropic default to other", "anthropic", "", "https://other.test", "old", "", false},
		{"new key entered", "openai", "https://api.good.test/v1", "https://other.test/v1", "old", "new", true},
		{"no key stored", "openai", "http://localhost:11434/v1", "http://localhost:1234/v1", "", "", true},
		{"same server, other path", "openai", "https://api.good.test/v1", "https://API.good.test:443/v2/", "old", "", true},
		{"anthropic default written out", "anthropic", "", "https://api.anthropic.com", "old", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			keys := &llm.MemoryKeys{}
			s := NewSettingsService(st, llm.NewManager(llm.NewDeps(st), keys))
			cfg, err := s.SaveProvider(ctx, model.ProviderConfig{Name: "x", Kind: c.kind, BaseURL: c.from}, c.stored)
			if err != nil {
				t.Fatal(err)
			}
			cfg.BaseURL = c.to
			_, err = s.SaveProvider(ctx, cfg, c.entered)
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok = %v", err, c.ok)
			}
			want, key := c.to, c.stored
			if !c.ok {
				want = c.from
			}
			if c.entered != "" {
				key = c.entered
			}
			if p, _ := st.Provider(ctx, cfg.ID); p.BaseURL != want {
				t.Errorf("address = %q, want %q", p.BaseURL, want)
			}
			if k, err := keys.Get(cfg.ID); k != key || (key == "") != errors.Is(err, llm.ErrNoKey) {
				t.Errorf("key = %q, %v", k, err)
			}
		})
	}
}
