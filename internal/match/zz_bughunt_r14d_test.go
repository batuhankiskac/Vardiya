package match

import (
	"context"
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type r14dRefuse struct{}

func (r14dRefuse) Run(context.Context, llm.Task, llm.Request) (llm.Response, error) {
	return llm.Response{}, llm.Permanent(errors.New("HTTP 401: invalid api key"))
}

// Matching again after a profile change, with a key that expired meanwhile or
// with no provider at all: the scores stay, marked as made with the old profile.
func TestBughuntR14DFailedRematchKeepsScores(t *testing.T) {
	for name, runner := range map[string]Runner{"refused": r14dRefuse{}, "none": nil} {
		e := newEnv(t)
		ctx := context.Background()
		id := e.ids[0]
		if _, err := e.st.DB().ExecContext(ctx, `UPDATE jobs SET match_status = 'ranked', match_score = 75, match_profile = 'old' WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
		e.eng.LLM = runner
		if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{id}, Limit: 1}); err != nil {
			t.Fatal(err)
		}
		var status, prof string
		var score float64
		if err := e.st.DB().QueryRowContext(ctx, `SELECT match_status, match_score, match_profile FROM jobs WHERE id = ?`, id).Scan(&status, &score, &prof); err != nil {
			t.Fatal(err)
		}
		if status != string(model.MatchRanked) || score != 75 || prof != "old" {
			t.Errorf("%s: %s %.0f %s, want the old score", name, status, score, prof)
		}
	}
}
