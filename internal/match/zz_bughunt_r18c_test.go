package match

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Hand-edited fields that hard filters read must be seen by the next run.
func TestR18CHandEditReachesHardFilters(t *testing.T) {
	for field, val := range map[string]string{"class_years": "1. sınıf", "gpa_min": "4.0"} {
		t.Run(field, func(t *testing.T) {
			ctx := context.Background()
			e := newEnv(t)
			req := RunRequest{IDs: e.ids[:1]}
			if _, err := e.eng.Execute(ctx, req); err != nil {
				t.Fatal(err)
			}
			if s := e.job(t, 0).MatchStatus; s != model.MatchRanked {
				t.Fatalf("setup: %s", s)
			}
			if err := e.st.SetUserField(ctx, e.ids[0], field, val); err != nil {
				t.Fatal(err)
			}
			if j := e.job(t, 0); HardFilters(e.prof, j, now).Passed {
				t.Skipf("setup: edit does not fail a filter: city=%q loc=%q req=%+v", j.City, j.LocationText, j.Requirements)
			}
			res, err := e.eng.Execute(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			if s := e.job(t, 0).MatchStatus; s != model.MatchFilteredOut {
				t.Errorf("status %q after the edit, want filtered_out (skipped=%d)", s, res.Skipped)
			}
		})
	}
}

// A profile edit marks scores stale; a rerun with a small top N must not drop
// the LLM scores of the jobs it does not reach.
func TestR18CRerunKeepsScoresOutsideTopN(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	ids := e.ids[:3]
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: ids}); err != nil {
		t.Fatal(err)
	}
	for i := range ids {
		if e.job(t, i).MatchStatus != model.MatchRanked {
			t.Fatalf("setup: job %d %s", i, e.job(t, i).MatchStatus)
		}
	}
	e.prof.Preferences.TargetRoles = append(e.prof.Preferences.TargetRoles, "Data Engineer")
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: ids, Limit: 1}); err != nil {
		t.Fatal(err)
	}
	for i := range ids {
		if j := e.job(t, i); j.MatchStatus != model.MatchRanked {
			t.Errorf("job %d lost its LLM score: %s", i, j.MatchStatus)
		}
	}
}

// A chosen embedding provider that cannot be opened must be reported like a
// failing one.
func TestR18CMissingEmbedderWarns(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	cfg := LoadSettings(ctx, e.st)
	cfg.Embedding = EmbeddingConfig{Mode: "provider", ProviderID: "gone", Model: "m"}
	if err := SaveSettings(ctx, e.st, cfg); err != nil {
		t.Fatal(err)
	}
	mgr := llm.NewManager(llm.NewDeps(e.st), &llm.MemoryKeys{})
	e.eng.Embedder = func(ctx context.Context, c EmbeddingConfig) (Embedder, error) {
		return ResolveEmbedder(ctx, c, mgr.Provider)
	}
	res, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:1]})
	if err != nil {
		t.Fatal(err)
	}
	if res.Warning == "" {
		t.Errorf("method %q used without a warning", res.Method)
	}
}

// A city typed by the user replaces the board's location in the city filter.
func TestR18CHandEditedCityBeatsLocationText(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	if err := e.st.SetUserField(ctx, e.ids[0], "city", "Ankara"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:1]}); err != nil {
		t.Fatal(err)
	}
	if j := e.job(t, 0); j.MatchStatus != model.MatchFilteredOut {
		t.Errorf("city %q (typed by the user) still passes the city filter through location %q: %s", j.City, j.LocationText, j.MatchStatus)
	}
}
