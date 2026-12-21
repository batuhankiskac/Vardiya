package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A reasoning model spends the completion budget on hidden reasoning first; a
// tiny limit gives finish_reason "length" and no visible text.
func TestBughuntR9CConnectionTestReasoningModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			A int `json:"max_completion_tokens"`
			B int `json:"max_tokens"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		limit, content, fin, out := req.A+req.B, "OK", "stop", 90
		if limit > 0 && limit < 90 {
			content, fin, out = "", "length", limit
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"1","object":"chat.completion","model":"m","choices":[{"index":0,"finish_reason":%q,"message":{"role":"assistant","content":%q}}],"usage":{"prompt_tokens":12,"completion_tokens":%d,"total_tokens":100}}`, fin, content, out)
	}))
	defer srv.Close()
	m, st := newTestManager(t, &fakeProvider{id: "p"}, 1)
	m.Factory = nil
	_ = m.keys.Set("p", "k")
	if err := st.SaveProvider(context.Background(), model.ProviderConfig{ID: "p", Name: "x", Kind: "openai", Preset: "openai", BaseURL: srv.URL, Model: "gpt-6-luna"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.TestConnection(context.Background(), "p", ""); err != nil {
		t.Errorf("working provider with a reasoning model fails the connection test: %v", err)
	}
}

// Some OpenAI-compatible endpoints put the reasoning into the content.
func TestBughuntR9CThinkBlockDraft(t *testing.T) {
	fp := &fakeProvider{id: "p", fn: func(int, Request) (Response, error) {
		return Response{Text: "<think>The shape is {\"name\": \"?\"} so I fill it.</think>\n" + goodJSON}, nil
	}}
	m, _ := newTestManager(t, fp, 1)
	schema := json.RawMessage(`{"type":"object","required":["name","kind","tags"],"properties":{"name":{"type":"string"},"kind":{"type":"string"},"tags":{"type":"array","items":{"type":"string"}}}}`)
	r, err := m.Run(context.Background(), structuredTask(), Request{User: "x", Schema: schema})
	if err != nil || !strings.Contains(string(r.JSON), `"kind"`) {
		t.Errorf("valid answer after a think block rejected: calls=%d err=%v json=%s", fp.calls, err, r.JSON)
	}
}
