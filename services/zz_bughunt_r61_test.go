package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Trying a provider uses the stored key, but never on another server, and stores nothing.
func TestR61TryProviderKeepsTheKey(t *testing.T) {
	ctx := context.Background()
	var got []string
	serve := func() *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = append(got, r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
		}))
	}
	own, other := serve(), serve()
	defer own.Close()
	defer other.Close()
	st, keys := openWatchStore(t), &llm.MemoryKeys{}
	s := NewSettingsService(st, llm.NewManager(llm.NewDeps(st), keys))
	cfg, err := s.SaveProvider(ctx, model.ProviderConfig{Name: "Mine", Kind: "openai", BaseURL: own.URL + "/v1", Model: "m"}, "good-key")
	if err != nil {
		t.Fatal(err)
	}
	if s.TryProvider(ctx, cfg, ""); len(got) != 1 || got[0] != "Bearer good-key" { // control
		t.Fatalf("stored key not used: %q", got)
	}
	moved := cfg
	moved.BaseURL = other.URL + "/v1"
	if r := s.TryProvider(ctx, moved, ""); r.OK || len(got) != 1 {
		t.Errorf("the stored key went to another server: %q", got)
	}
	if s.TryProvider(ctx, moved, "typed"); len(got) != 2 || got[1] != "Bearer typed" {
		t.Errorf("typed key not used: %q", got)
	}
	if p, _ := st.Provider(ctx, cfg.ID); p.BaseURL != cfg.BaseURL {
		t.Errorf("address stored: %s", p.BaseURL)
	}
	if k, _ := keys.Get(cfg.ID); k != "good-key" {
		t.Errorf("key stored: %s", k)
	}
	// An entry of the keychain that is no provider is not read.
	_ = keys.Set("email.imap.password", "mailbox")
	alien := moved
	alien.ID = "email.imap.password"
	if s.TryProvider(ctx, alien, ""); len(got) != 2 {
		t.Errorf("another secret was sent: %q", got)
	}
}
