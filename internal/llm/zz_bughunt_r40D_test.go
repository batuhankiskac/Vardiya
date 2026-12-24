package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// r40dRun asks a fake server through the real adapter and the manager.
func r40dRun(t *testing.T, cfg model.ProviderConfig, key string, status int, body string) (error, []model.UsageSummary, int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	m, st := newTestManager(t, &fakeProvider{id: "p"}, 1)
	m.Factory = nil
	cfg.ID, cfg.Name, cfg.BaseURL = "p", "P", srv.URL+"/v1"
	if err := st.SaveProvider(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	_ = m.keys.Set("p", key)
	_, err := m.RunOn(context.Background(), "p", Task{Class: ClassBulk, Name: "match"}, Request{User: "x"})
	u, uerr := st.UsageSummary(context.Background())
	if uerr != nil {
		t.Fatal(uerr)
	}
	return err, u, calls
}

func TestBughuntR40DKeyIsNotRepeatedInErrors(t *testing.T) {
	const key = "sk-test-0123456789"
	for _, cfg := range []model.ProviderConfig{{Kind: "openai", Model: "m"}, {Kind: "anthropic", Preset: "anthropic", Model: "m"}} {
		err, _, _ := r40dRun(t, cfg, key, 401, `{"type":"error","error":{"type":"x","message":"Incorrect API key provided: `+key+`"}}`)
		if err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "Incorrect API key provided") {
			t.Errorf("%s: %v", cfg.Kind, err)
		}
	}
	if got := withoutKey("ollama model not found", "ollama"); got != "ollama model not found" {
		t.Errorf("placeholder key: %q", got)
	}
}

// A refusal is billed like any other answer.
func TestBughuntR40DRefusalIsInTheUsage(t *testing.T) {
	for _, c := range []struct {
		cfg  model.ProviderConfig
		body string
	}{
		{model.ProviderConfig{Kind: "anthropic", Preset: "anthropic", Model: "claude-haiku-4-5"},
			`{"id":"m","type":"message","role":"assistant","model":"claude-haiku-4-5","stop_reason":"refusal","content":[{"type":"text","text":"no"}],"usage":{"input_tokens":1000,"output_tokens":10}}`},
		{model.ProviderConfig{Kind: "openai", Preset: "openai", Model: "gpt-4o-mini"},
			`{"id":"c","object":"chat.completion","model":"gpt-4o-mini","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":null,"refusal":"no"}}],"usage":{"prompt_tokens":1000,"completion_tokens":10,"total_tokens":1010}}`},
	} {
		err, u, calls := r40dRun(t, c.cfg, "k", 200, c.body)
		if !IsItemError(err) || calls != 1 {
			t.Errorf("%s: %d calls, %v", c.cfg.Kind, calls, err)
		}
		if len(u) != 1 || u[0].TokensIn != 1000 || u[0].TokensOut != 10 || !u[0].CostKnown || u[0].CostUSD <= 0 || u[0].Errors != 1 {
			t.Errorf("%s: usage %+v", c.cfg.Kind, u)
		}
	}
}

// OpenAI sends an empty balance as 429, like a rate limit.
func TestBughuntR40DEmptyBalanceStops(t *testing.T) {
	body := func(code string) string {
		return `{"error":{"message":"You exceeded your current quota, please check your plan and billing details.","type":"` + code + `","param":null,"code":"` + code + `"}}`
	}
	for _, c := range []struct {
		preset, code string
		want         Fault
		calls        int
	}{
		{"openai", "insufficient_quota", FaultRejected, 1},
		{"openai", "rate_limit_exceeded", FaultDown, 3},
		{"gemini", "insufficient_quota", FaultDown, 3},
	} {
		err, _, calls := r40dRun(t, model.ProviderConfig{Kind: "openai", Preset: c.preset, Model: "m"}, "k", 429, body(c.code))
		if FaultOf(err) != c.want || calls != c.calls {
			t.Errorf("%s %s: fault %d, %d calls", c.preset, c.code, FaultOf(err), calls)
		}
	}
}

// Texts from code.claude.com/docs/en/errors.
func TestBughuntR40DClaudeLimits(t *testing.T) {
	for msg, lasting := range map[string]bool{
		"You've hit your session limit · resets 3:45pm":                             true,
		"You've hit your weekly limit · resets Mon 12:00am":                         true,
		"Credit balance is too low":                                                 true,
		"There's an issue with the selected model (x).":                             true,
		"API Error: 400 This organization has been disabled.":                       true,
		"Claude AI usage limit reached":                                             true,
		"Not logged in · Please run /login":                                         true,
		"API Error: Repeated 529 Overloaded errors":                                 false,
		"API Error: 500 Internal server error":                                      false,
		"API Error: Server is temporarily limiting requests (not your usage limit)": false,
	} {
		if err := claudeError(claudeResult{Result: msg}); isRetryable(err) == lasting {
			t.Errorf("%q: retryable = %v", msg, !lasting)
		}
	}
}
