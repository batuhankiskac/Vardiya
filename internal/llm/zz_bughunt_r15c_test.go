package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r15cRun(t *testing.T, preset string, h http.HandlerFunc) (Response, error, int) {
	t.Helper()
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n++; h(w, r) }))
	defer srv.Close()
	m, _ := newTestManager(t, &fakeProvider{id: "p"}, 1)
	m.Factory = func(model.ProviderConfig, string) (Provider, error) {
		return NewOpenAICompat("p", preset, srv.URL, "k", StructSchema)
	}
	resp, err := m.Run(context.Background(), structuredTask(), Request{User: "u", Schema: json.RawMessage(`{"type":"object","required":["name"],"properties":{"name":{"type":"string"}}}`), MaxTokens: 1500})
	return resp, err, n
}

func r15cChat(w http.ResponseWriter, finish, msg string) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"id":"1","object":"chat.completion","model":"m","choices":[{"index":0,"finish_reason":%q,"message":%s}],"usage":{"prompt_tokens":900,"completion_tokens":1500}}`, finish, msg)
}

// A reasoning model that spends the whole limit: same request, same limit.
func TestBughuntR15CLengthEmpty(t *testing.T) {
	_, err, n := r15cRun(t, "openai", func(w http.ResponseWriter, _ *http.Request) {
		r15cChat(w, "length", `{"role":"assistant","content":""}`)
	})
	t.Logf("%d paid calls, error %q, fault %v", n, err, FaultOf(err))
	if n > 2 || !strings.Contains(fmt.Sprint(err), "token") && !strings.Contains(fmt.Sprint(err), "limit") {
		t.Errorf("%d paid calls for an answer cut at the token limit; error does not say so: %v", n, err)
	}
}

func TestBughuntR15CLengthTruncated(t *testing.T) {
	_, err, n := r15cRun(t, "openai", func(w http.ResponseWriter, _ *http.Request) {
		r15cChat(w, "length", `{"role":"assistant","content":"{\"name\":\"Den"}`)
	})
	if !strings.Contains(fmt.Sprint(err), "token") && !strings.Contains(fmt.Sprint(err), "limit") {
		t.Errorf("%d calls; the error does not say that the answer was cut: %v", n, err)
	}
}

func TestBughuntR15CRefusal(t *testing.T) {
	_, err, n := r15cRun(t, "openai", func(w http.ResponseWriter, _ *http.Request) {
		r15cChat(w, "stop", `{"role":"assistant","content":null,"refusal":"I cannot help with that request."}`)
	})
	t.Logf("fault %v", FaultOf(err))
	if n > 1 || !strings.Contains(fmt.Sprint(err), "cannot help") {
		t.Errorf("%d paid calls, error %v", n, err)
	}
}

// Chat templates that open the think block in the prompt leave only the end tag.
func TestBughuntR15CThinkWithoutStart(t *testing.T) {
	raw, err := ExtractJSON("Maybe {\"name\":\"draft\"} but no.\n</think>\n{\"name\":\"final\"}")
	if err != nil || string(raw) != `{"name":"final"}` {
		t.Errorf("got %s, %v", raw, err)
	}
}

// Simulates the documented 400 of the Messages API for schema keywords it does
// not support; the OpenAI adapter falls back to the prompt in the same case.
func TestBughuntR15CAnthropicSchemaRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(string(b), `"minimum"`) {
			w.WriteHeader(400)
			io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"output_config.format.schema: For 'integer' type, properties maximum, minimum are not supported"}}`)
			return
		}
		io.WriteString(w, `{"id":"m1","type":"message","role":"assistant","model":"c","stop_reason":"end_turn","content":[{"type":"text","text":"{\"structure\":3}"}],"usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	defer srv.Close()
	m, _ := newTestManager(t, &fakeProvider{id: "p"}, 1)
	m.Factory = func(model.ProviderConfig, string) (Provider, error) { return NewAnthropic("p", srv.URL, "k"), nil }
	_, err := m.Run(context.Background(), structuredTask(), Request{User: "u", Schema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["structure"],"properties":{"structure":{"type":"integer","minimum":1,"maximum":5}}}`)})
	if err != nil {
		t.Errorf("no fallback: %v", err)
	}
}

func r15cCLI(t *testing.T, k Kind, out string) (Response, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	p := filepath.Join(t.TempDir(), "fake")
	if err := os.WriteFile(p, []byte("#!/bin/sh\ncat <<'X'\n"+out+"\nX\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return (&CLI{PID: "c", K: k, Path: p}).Complete(context.Background(), Request{User: "u"})
}

func TestBughuntR15CVibeErrorOnStdout(t *testing.T) {
	r, err := r15cCLI(t, KindCLIVibe, "Error: rate limit exceeded, try again later")
	if err == nil {
		t.Errorf("exit 1 taken as the model's answer: %q", r.Text)
	}
}

func TestBughuntR15COpenCodeErrorEvent(t *testing.T) {
	_, err := r15cCLI(t, KindCLIOpenCode, `{"type":"error","error":{"name":"ProviderAuthError","data":{"message":"invalid api key"}}}`)
	if !strings.Contains(fmt.Sprint(err), "invalid api key") {
		t.Errorf("reason lost: %v", err)
	}
}
