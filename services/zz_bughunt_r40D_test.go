package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The model of an edited provider was tested and saved, but the tasks went on
// asking for the replaced one.
func TestBughuntR40DTasksFollowTheModelOfAnEditedProvider(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	s := NewSettingsService(st, m)
	cfg, err := s.SaveProvider(ctx, model.ProviderConfig{Name: "x", Kind: "openai", BaseURL: "https://api.good.test/v1", Model: "old"}, "key")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetRoute(ctx, llm.ClassBulk, cfg.ID, "old"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRoute(ctx, llm.ClassQuality, cfg.ID, "own choice"); err != nil {
		t.Fatal(err)
	}
	cfg.Model = "new"
	if _, err := s.SaveProvider(ctx, cfg, ""); err != nil {
		t.Fatal(err)
	}
	if r, _ := m.Route(ctx, llm.ClassBulk); r.Model != "new" {
		t.Errorf("bulk asks for %q", r.Model)
	}
	if r, _ := m.Route(ctx, llm.ClassQuality); r.Model != "own choice" {
		t.Errorf("quality asks for %q", r.Model)
	}
}
