package match

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR43LeftoverItemOfOldProfile(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	pl, _ := json.Marshal(rerankPayload{JobID: e.ids[0], Profile: "old", Method: "bm25"})
	if _, err := e.st.Enqueue(ctx, store.KindRerank, store.QueueKey(store.KindRerank, e.ids[0]), string(pl), 0); err != nil {
		t.Fatal(err)
	}
	res, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:2], Selected: true})
	if err != nil {
		t.Fatal(err)
	}
	if j := e.job(t, 0); j.MatchStatus != model.MatchRanked || res.Ranked != 2 {
		t.Errorf("chosen job is %q, ranked %d of 2, failed %d, warning %q", j.MatchStatus, res.Ranked, res.Failed, res.Warning)
	}
}
