package match

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Matching again with a refused key: jobs that keep their older score were
// missing from the summary and the progress.
func TestBughuntR40DCountsAddUpAfterRefusedKey(t *testing.T) {
	e := newEnv(t)
	e.eng.Workers = 1
	ctx := context.Background()
	req := RunRequest{IDs: e.ids[:3], Selected: true}
	if res, err := e.eng.Execute(ctx, req); err != nil || res.Ranked != 3 {
		t.Fatalf("%+v %v", res, err)
	}
	e.prof.Skills[0].Items[0].Level = "advanced"
	e.prov.fn = func(string) (string, error) { return "", &llm.APIError{Status: 401, Message: "bad key"} }
	var last model.MatchProgress
	e.eng.Emit = func(p model.MatchProgress) { last = p }
	res, err := e.eng.Execute(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 1 || res.Skipped != 2 || last.Done != 3 {
		t.Errorf("result %+v, progress %+v", res, last)
	}
}
