package match

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// MT-1: an error that concerns one job only (empty posting text, or an answer
// that stays invalid after the repair retry) must not abort the whole run and
// delete the remaining queue.
func TestBughuntMT1(t *testing.T) {
	ctx := context.Background()

	t.Run("empty posting", func(t *testing.T) {
		e := newEnv(t)
		e.eng.Workers = 1
		// The first job of the batch has no usable text.
		if _, err := e.st.DB().Exec(`UPDATE jobs SET description_text = '-' WHERE id = ?`, e.ids[0]); err != nil {
			t.Fatal(err)
		}
		e.eng.Embedder = nil
		res, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:3], Selected: true})
		if err != nil {
			t.Fatal(err)
		}
		if res.Failed != 1 || res.Ranked != 2 {
			t.Fatalf("one empty posting aborted the batch: %+v", res)
		}
	})

	t.Run("invalid answer for one job", func(t *testing.T) {
		e := newEnv(t)
		e.eng.Workers = 1
		e.prov.fn = func(user string) (string, error) {
			if strings.Contains(user, "Backend Developer Intern") {
				return "not json at all", nil
			}
			return answer(user)
		}
		res, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:3], Selected: true})
		if err != nil {
			t.Fatal(err)
		}
		if res.Failed != 1 || res.Ranked != 2 {
			t.Fatalf("one invalid answer aborted the batch: %+v", res)
		}
	})
}

// MT-2: when no provider is routed (or the key is bad) the run stops, but the
// candidates it had already prefiltered must keep their prefilter result, as
// they do when the engine has no LLM at all.
func TestBughuntMT2(t *testing.T) {
	e := newEnv(t)
	e.eng.Workers = 1
	for _, c := range []string{llm.ClassBulk, llm.ClassQuality} {
		if err := e.st.SetSetting(context.Background(), model.SettingRoutingKey(c), ""); err != nil {
			t.Fatal(err)
		}
	}
	res, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids[:3]})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Local || res.Failed != 0 {
		t.Errorf("a run without a provider ends with the approximate fit, not with errors: %+v", res)
	}
	for i := range 3 {
		if j := e.job(t, i); j.MatchStatus != model.MatchPrefiltered {
			t.Errorf("job %d: status = %q, want prefiltered (%+v)", i, j.MatchStatus, res)
		}
	}
}
