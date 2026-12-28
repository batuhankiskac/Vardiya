// file: internal/match/zz_bughunt_r59c_test.go
package match

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// OpenRouter answers one request its moderation flagged with 403. That is the
// posting's fault, but it is taken for a refused key and ends the whole run.
func TestR59COneFlaggedPostingDoesNotStopTheRun(t *testing.T) {
	const flagged = `{"error":{"code":403,"message":"openai/gpt-x requires moderation on OpenAI. Your input was flagged for \"violence\". No credits were charged.","metadata":{"reasons":["violence"],"flagged_input":"...","provider_name":"OpenAI"}}}`
	for name, c := range map[string]struct {
		body    string
		all     bool // every request fails
		aborted bool
	}{
		"control: the key is refused": {`{"error":{"code":403,"message":"Key not permitted to use this model"}}`, true, true},
		"control: no failure":         {"", false, false},
		"one posting is flagged":      {flagged, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(403)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			refuse, err := llm.NewOpenAICompat("fake", "openrouter", srv.URL, "k", llm.StructSchema)
			if err != nil {
				t.Fatal(err)
			}
			e := newEnv(t)
			e.eng.Workers = 1
			e.prov.fn = func(user string) (string, error) {
				if c.body != "" && (c.all || strings.Contains(user, "Title: Backend Developer Intern")) {
					_, err := refuse.Complete(context.Background(), llm.Request{Model: "m", User: user})
					return "", err
				}
				return answer(user)
			}
			res, err := e.eng.Execute(context.Background(), RunRequest{IDs: e.ids[:3], Selected: true})
			if err != nil {
				t.Fatal(err)
			}
			if res.Aborted != c.aborted {
				t.Errorf("aborted = %v, want %v: %+v", res.Aborted, c.aborted, res)
			}
			for i := 1; i < 3 && !c.aborted; i++ {
				if j := e.job(t, i); j.MatchStatus != model.MatchRanked {
					t.Errorf("%s was not scored: %q", j.Title, j.MatchStatus)
				}
			}
		})
	}
}
