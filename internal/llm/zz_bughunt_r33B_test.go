package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// An app started from the Finder has a short PATH: a program installed with npm
// is a script for "node", which stands in the same folder.
func TestBughuntR33BScriptFindsItsInterpreter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake program is a shell script")
	}
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "fakenode"), []byte("#!/bin/sh\nexec /bin/sh \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(d, "copilot")
	if err := os.WriteFile(bin, []byte("#!/usr/bin/env fakenode\n[ \"$1\" = --version ] || cat >/dev/null\necho \"ok $PATH\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := &CLI{PID: "x", K: KindCLICopilot, Path: bin, Env: []string{"PATH=/usr/bin:/bin"}}
	resp, err := c.Complete(context.Background(), Request{User: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(resp.Text, "ok /usr/bin:/bin:") {
		t.Errorf("the folders of the user's PATH must come first: %q", resp.Text)
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	if v := CLIVersion(bin); !strings.HasPrefix(v, "ok") {
		t.Errorf("version = %q", v)
	}
}

// Windows hands the arguments of a .cmd file to cmd.exe, which stops at a line
// break and gives quotes, <, > and & its own meaning.
func TestBughuntR33BBatchFileArguments(t *testing.T) {
	const out = `{"type":"result","is_error":false,"result":"{\"name\":\"x\",\"kind\":\"a\",\"tags\":[]}"}`
	run := func(name string) (*CLI, string, string) {
		path, argsFile := fakeCLIEnv(t, name, out, 0, "cat system.txt > \"$0.system\" 2>/dev/null\n")
		c := &CLI{PID: "cc", K: KindCLIClaude, Path: path}
		if _, err := c.Complete(context.Background(), Request{System: "one\n\"two\" <b> & three", User: "u", Schema: json.RawMessage("{\n \"type\": \"object\"}")}); err != nil {
			t.Fatal(err)
		}
		return c, readFile(t, argsFile), readFile(t, path+".system")
	}
	c, args, system := run("claude.CMD")
	if strings.ContainsAny(args, `"<>&`) || strings.Contains(args, "three") {
		t.Errorf("arguments cmd.exe would break:\n%s", args)
	}
	if system != "one\n\"two\" <b> & three" {
		t.Errorf("system prompt = %q", system)
	}
	if c.NativeSchema() {
		t.Error("the schema has to go into the prompt")
	}
	c, args, _ = run("claude")
	if !c.NativeSchema() || !strings.Contains(args, "--json-schema\n") || !strings.Contains(args, "--system-prompt\none\n") {
		t.Errorf("a normal program keeps its arguments:\n%s", args)
	}
}

// Claude Code uses a small model next to the chosen one; Gemini CLI too.
func TestBughuntR33BModelOfTheAnswer(t *testing.T) {
	claude := `{"type":"result","result":"ok","modelUsage":{"claude-haiku-4-5":{"outputTokens":9},"claude-sonnet-5":{"outputTokens":900},"claude-a":{"outputTokens":3}}}`
	gemini := `{"response":"ok","stats":{"models":{"gemini-flash-lite":{"tokens":{"candidates":9}},"gemini-pro":{"tokens":{"candidates":900}},"gemini-a":{"tokens":{"candidates":3}}}}}`
	for _, c := range []struct {
		kind      Kind
		out, want string
	}{{KindCLIClaude, claude, "claude-sonnet-5"}, {KindCLIGemini, gemini, "gemini-pro"}} {
		path, _ := fakeCLI(t, "cli", c.out, 0)
		for range 12 { // the order of a map is random
			resp, err := (&CLI{PID: "x", K: c.kind, Path: path}).Complete(context.Background(), Request{User: "x"})
			if err != nil || resp.Model != c.want {
				t.Fatalf("%s: model = %q, err = %v; want %q", c.kind, resp.Model, err, c.want)
			}
		}
	}
}

// Reasoning models refuse max_tokens and a temperature with a 400.
func TestBughuntR33BRefusedParameters(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		w.Header().Set("Content-Type", "application/json")
		msg := ""
		switch {
		case b["max_tokens"] != nil:
			msg = "Unsupported parameter: 'max_tokens' is not supported with this model. Use 'max_completion_tokens' instead."
		case b["temperature"] != nil:
			msg = "Unsupported value: 'temperature' does not support 0.2 with this model. Only the default (1) value is supported."
		default:
			io.WriteString(w, openaiOK)
			return
		}
		w.WriteHeader(400)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": msg, "type": "invalid_request_error"}})
	}))
	defer srv.Close()
	a, err := NewOpenAICompat("az", "azure_openai", srv.URL+"/v1", "k", StructSchema)
	if err != nil {
		t.Fatal(err)
	}
	temp := 0.2
	req := Request{Model: "my-deployment", User: "hi", MaxTokens: 500, Temperature: &temp, Schema: json.RawMessage(testSchema)}
	if _, err := a.Complete(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	last := bodies[len(bodies)-1]
	if last["max_completion_tokens"] != float64(500) || last["response_format"] == nil {
		t.Errorf("limit or schema lost: %v", last)
	}
	n := len(bodies)
	if _, err := a.Complete(context.Background(), req); err != nil || len(bodies) != n+1 {
		t.Errorf("the second request must know the model: %d requests, err = %v", len(bodies)-n, err)
	}
}

// Another 400 is not asked again and again.
func TestBughuntR33BOtherRefusals(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		io.WriteString(w, `{"error":{"message":"temperature and max_completion_tokens are wrong"}}`)
	}))
	defer srv.Close()
	a, _ := NewOpenAICompat("x", "", srv.URL+"/v1", "k", StructSchema)
	temp := 0.2
	if _, err := a.Complete(context.Background(), Request{Model: "m", User: "hi", MaxTokens: 5, Temperature: &temp}); err == nil || n > 3 {
		t.Errorf("err = %v after %d requests", err, n)
	}
}

// Variables of the user's shell are meant for other programs.
func TestBughuntR33BNoOpenAIEnvironment(t *testing.T) {
	t.Setenv("OPENAI_ORG_ID", "org-work")
	t.Setenv("OPENAI_PROJECT_ID", "proj-work")
	t.Setenv("OPENAI_CUSTOM_HEADERS", "X-Company-Token: secret")
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, openaiOK)
	}))
	defer srv.Close()
	a, _ := NewOpenAICompat("x", "groq", srv.URL+"/v1", "k", StructSchema)
	if _, err := a.Complete(context.Background(), Request{Model: "m", User: "hi"}); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"OpenAI-Organization", "OpenAI-Project", "X-Company-Token"} {
		if v := got.Get(h); v != "" {
			t.Errorf("%s: %q sent to the provider", h, v)
		}
	}
	if got.Get("Authorization") != "Bearer k" {
		t.Errorf("Authorization = %q", got.Get("Authorization"))
	}
}

func TestBughuntR33BClaudePrices(t *testing.T) {
	for _, c := range []struct {
		preset, model string
		want          float64 // one million tokens in and out
	}{
		{"anthropic", "claude-opus-5-6", 24}, {"anthropic", "claude-opus-5-5", 24}, {"anthropic", "claude-opus-5", 30},
		{"anthropic", "claude-opus-4-6", 30}, {"openrouter", "anthropic/claude-opus-4.8", 30}, {"anthropic", "claude-opus-4-1", 90},
		{"anthropic", "claude-sonnet-5-6", 12}, {"anthropic", "claude-sonnet-5", 12}, {"anthropic", "claude-sonnet-4-6", 18},
		{"anthropic", "claude-haiku-5-5", 0.6}, {"anthropic", "claude-haiku-4-5", 6}, {"openrouter", "anthropic/claude-haiku-4.5", 6},
		{"openai", "gpt-4.1-mini", 2},
		{"openrouter", "mistralai/mistral-small-3.2-24b-instruct:free", 0}, {"openrouter", "mistralai/mistral-small-3.2-24b-instruct", 0.8},
	} {
		got, ok := EstimateCost(c.preset, c.model, Usage{In: 1e6, Out: 1e6})
		if !ok || got < c.want-0.001 || got > c.want+0.001 {
			t.Errorf("%s: %.2f %v, want %.2f", c.model, got, ok, c.want)
		}
	}
}
