// file: internal/llm/zz_bughunt_r49c_test.go
package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func r49Manager(t *testing.T, p Provider) *Manager {
	t.Helper()
	m, _ := newTestManager(t, &fakeProvider{id: "p"}, 1)
	m.entries["p"] = &entry{p: p, sem: make(chan struct{}, 1)}
	m.Sleep = func(context.Context, time.Duration) error { return nil }
	return m
}

// An unknown or retired model, or a wrong address, is a 404: every call fails
// until the user changes the settings.
func TestR49NotFoundIsRefusedNotDown(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		anthropic  bool
		want       Fault
	}{
		{"openai, unknown model", `{"error":{"message":"The model 'gpt-0' does not exist or you do not have access to it.","type":"invalid_request_error","code":"model_not_found"}}`, 404, false, FaultRejected},
		{"anthropic, retired model", `{"type":"error","error":{"type":"not_found_error","message":"model: claude-0"}}`, 404, true, FaultRejected},
		{"wrong address", `404 page not found`, 404, false, FaultRejected},
		// controls
		{"the same text as 400", `{"error":{"message":"The model 'gpt-0' does not exist or you do not have access to it."}}`, 400, false, FaultRejected},
		{"bad key", `{"error":{"message":"no"}}`, 401, false, FaultRejected},
		{"outage", `{"error":{"message":"busy"}}`, 503, false, FaultDown},
		{"rate limit", `{"error":{"message":"slow down"}}`, 429, false, FaultDown},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			fmt.Fprint(w, tc.body)
		}))
		var p Provider = NewAnthropic("p", srv.URL, "test-key-123")
		if !tc.anthropic {
			o, err := NewOpenAICompat("p", "", srv.URL, "test-key-123", StructPrompt)
			if err != nil {
				t.Fatal(err)
			}
			p = o
		}
		_, err := r49Manager(t, p).RunOn(context.Background(), "p", Task{Name: "x", NoCache: true}, Request{Model: "m", User: "hi"})
		srv.Close()
		if got := FaultOf(err); err == nil || got != tc.want {
			t.Errorf("%s: fault %d, want %d (%v)", tc.name, got, tc.want, err)
		}
	}
}

// A reasoning model that reaches the token limit while it still thinks has
// given no answer: the draft in its thoughts is not one.
func TestR49DraftInUnfinishedThoughts(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","required":["city"],"properties":{"city":{"type":"string"}}}`)
	const final = `{"city":"Ankara"}`
	for _, tc := range []struct{ name, first, reason string }{
		{"cut while thinking", `<think>Maybe {"city":"Istanbul"}? No, the text says the office moved to`, "length"},
		// controls
		{"thoughts finished", `<think>Maybe {"city":"Istanbul"}? No.</think>` + final, "stop"},
		{"cut answer", `{"city":"Ank`, "length"},
		{"plain", final, "stop"},
	} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			text, reason := tc.first, tc.reason
			if calls.Add(1) > 1 {
				text, reason = final, "stop"
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"model": "m", "choices": []any{map[string]any{
				"finish_reason": reason, "message": map[string]any{"role": "assistant", "content": text}}}})
		}))
		p, err := NewOpenAICompat("p", "ollama", srv.URL, "", StructSchema)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := r49Manager(t, p).RunOn(context.Background(), "p", Task{Name: "x", NoCache: true}, Request{Model: "m", User: "hi", Schema: schema, MaxTokens: 100})
		srv.Close()
		if err != nil || strings.TrimSpace(string(resp.JSON)) != final {
			t.Errorf("%s: accepted %s after %d calls (%v), want %s", tc.name, resp.JSON, calls.Load(), err, final)
		}
	}
}
