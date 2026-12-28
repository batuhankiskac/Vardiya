package match

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 73, reviewer B. A run over the list takes minutes and waits in a queue. A posting the
// user meanwhile puts away (merges as a copy, hides) is still sent to the paid provider.
func TestR73BPutAwayWhileWaitingForAScore(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name     string
		do       func(e *env, first, waiting int64) error // while the first posting is scored
		selected bool
		sent     bool // the waiting one is sent
	}{
		{"merged into the first", func(e *env, first, waiting int64) error {
			return e.st.MergeJobs(ctx, waiting, first, "2026-12-01T01:00:00Z")
		}, false, false},
		{"hidden", func(e *env, _, waiting int64) error {
			return e.st.SetUserState(ctx, waiting, model.StateHidden)
		}, false, false},
		{"control: nothing done", func(*env, int64, int64) error { return nil }, false, true},
		{"control: saved", func(e *env, _, waiting int64) error {
			return e.st.SetUserState(ctx, waiting, model.StateSaved)
		}, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.eng.Workers = 1
			titles := map[string]int64{"Backend Developer Intern": e.ids[0], "Go Engineer Intern": e.ids[1]}
			var sent []string
			e.prov.fn = func(user string) (string, error) {
				for title, id := range titles {
					if !strings.Contains(user, title) {
						continue
					}
					sent = append(sent, title)
					if len(sent) == 1 {
						other := e.ids[0] + e.ids[1] - id
						if err := c.do(e, id, other); err != nil {
							t.Error(err)
						}
					}
				}
				return answer(user)
			}
			if _, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:2], Selected: c.selected}); err != nil {
				t.Fatal(err)
			}
			if got := len(sent) == 2; got != c.sent {
				t.Errorf("sent to the provider: %q; the waiting one sent = %v, want %v", sent, got, c.sent)
			}
		})
	}
}

// A hidden posting the user scores on purpose is sent.
func TestR73HiddenScoredOnPurpose(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	if err := e.st.SetUserState(ctx, e.ids[0], model.StateHidden); err != nil {
		t.Fatal(err)
	}
	calls := 0
	e.prov.fn = func(user string) (string, error) { calls++; return answer(user) }
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:1], Selected: true}); err != nil || calls != 1 {
		t.Errorf("%d calls, want 1 (%v)", calls, err)
	}
}
