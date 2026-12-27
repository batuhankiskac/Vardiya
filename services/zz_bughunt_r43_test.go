package services

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR43Providers(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/html") {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html>hi</html>")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{not json")
	}))
	defer web.Close()
	m := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	s, ms := NewSettingsService(st, m), &MatchService{store: st}

	var cfg model.ProviderConfig
	for _, base := range []string{"/html/v1", "/broken/v1"} {
		if cfg, err = s.SaveProvider(ctx, model.ProviderConfig{Name: "x", Kind: "openai", BaseURL: web.URL + base, Model: "m"}, "key"); err != nil {
			t.Fatal(err)
		}
		if r := s.TestProvider(ctx, cfg.ID, ""); r.OK || !strings.Contains(r.Message, i18n.L("llm.err.notAPI")) {
			t.Errorf("%s: %+v", base, r)
		}
	}

	if err := s.SetRoute(ctx, llm.ClassBulk, cfg.ID, "m"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRoute(ctx, llm.ClassBulk, "", ""); err != nil {
		t.Errorf("back to none: %v", err)
	}
	if r, _ := m.Route(ctx, llm.ClassBulk); r.ProviderID != "" {
		t.Errorf("still routed to %q", r.ProviderID)
	}

	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T09:00:00Z", []model.Job{{CanonicalKey: "a|b", Source: model.ATSLever, SourceID: "1", Title: "Nurse", Company: "Acme", CompanySlug: "acme"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET match_status = 'ranked', match_reasons = json_object('provider', ?) WHERE id = ?`, cfg.ID, ids[0]); err != nil {
		t.Fatal(err)
	}
	provider := func() string {
		j, err := NewJobService(st).GetJob(ctx, ids[0])
		if err != nil || j.MatchReasons == nil {
			t.Fatal(j.MatchReasons, err)
		}
		return j.MatchReasons.Provider
	}
	if p := provider(); p != "x" {
		t.Errorf("score by %q, want the name", p)
	}

	set := match.DefaultSettings()
	set.Embedding = match.EmbeddingConfig{Mode: "provider", ProviderID: cfg.ID, Model: "e"}
	if err := ms.SaveSettings(ctx, set); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProvider(ctx, cfg.ID); err != nil {
		t.Fatal(err)
	}
	if e := match.LoadSettings(ctx, st).Embedding; e.ProviderID != "" {
		t.Errorf("embedding settings keep the deleted provider: %+v", e)
	}
	if err := ms.SaveSettings(ctx, set); err == nil {
		t.Error("a deleted embedding provider was saved")
	}
	if p := provider(); strings.HasPrefix(p, "custom-") {
		t.Errorf("score by %q", p)
	}

	// Added by itself under its name in the language of that day.
	if err := st.SaveProvider(ctx, model.ProviderConfig{ID: "cli_claude", Name: i18n.T(i18n.TR, "preset.cli_claude.name"), Kind: "cli_claude", Preset: "cli_claude"}); err != nil {
		t.Fatal(err)
	}
	before := i18n.Current()
	i18n.SetCurrent(i18n.EN)
	defer i18n.SetCurrent(before)
	if snap, err := s.Snapshot(ctx); err != nil || len(snap.Providers) != 2 || !strings.Contains(snap.Providers[0].Name+snap.Providers[1].Name, "(subscription)") {
		t.Errorf("providers %+v, %v", snap.Providers, err)
	}
}
