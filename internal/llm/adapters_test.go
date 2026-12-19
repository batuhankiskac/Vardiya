package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const openaiOK = `{"id":"c1","object":"chat.completion","model":"gpt-test","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"{\"name\":\"x\",\"kind\":\"a\",\"tags\":[]}"}}],"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18,"prompt_tokens_details":{"cached_tokens":3}}}`

func TestOpenAICompat_Schema(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, openaiOK)
	}))
	defer srv.Close()

	a, err := NewOpenAICompat("p1", "openai", srv.URL+"/v1", "sk-test", StructSchema)
	if err != nil {
		t.Fatal(err)
	}
	temp := 0.0
	resp, err := a.Complete(context.Background(), Request{Model: "gpt-4o-mini", System: "sys", User: "hi",
		Schema: json.RawMessage(testSchema), SchemaName: "job", MaxTokens: 100, Temperature: &temp})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer sk-test" {
		t.Errorf("path=%q auth=%q", gotPath, gotAuth)
	}
	rf, _ := gotBody["response_format"].(map[string]any)
	if rf["type"] != "json_schema" {
		t.Errorf("response_format = %v", rf)
	}
	js, _ := rf["json_schema"].(map[string]any)
	if js["name"] != "job" || js["strict"] != true || js["schema"] == nil {
		t.Errorf("json_schema = %v", js)
	}
	if gotBody["max_completion_tokens"] == nil {
		t.Errorf("openai preset must use max_completion_tokens: %v", gotBody)
	}
	msgs, _ := gotBody["messages"].([]any)
	if len(msgs) != 2 {
		t.Errorf("messages = %v", msgs)
	}
	if resp.Usage.In != 11 || resp.Usage.Out != 7 || resp.Usage.CachedIn != 3 || !strings.Contains(resp.Text, `"name"`) {
		t.Errorf("resp = %+v", resp)
	}
}

func TestOpenAICompat_ErrorsAndFallback(t *testing.T) {
	var calls atomic.Int32
	var sawFormat atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "response_format") {
			sawFormat.Store(true)
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"message":"response_format not supported","type":"invalid_request_error"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, openaiOK)
	}))
	defer srv.Close()
	a, _ := NewOpenAICompat("p", "custom", srv.URL, "k", StructSchema)
	resp, err := a.Complete(context.Background(), Request{Model: "m", User: "hi", Schema: json.RawMessage(testSchema)})
	if err != nil {
		t.Fatalf("fallback failed: %v", err)
	}
	if !sawFormat.Load() || calls.Load() != 2 || resp.Text == "" {
		t.Errorf("calls=%d sawFormat=%v", calls.Load(), sawFormat.Load())
	}

	// 429 with Retry-After surfaces as retryable APIError.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"message":"slow down"}}`)
	}))
	defer srv2.Close()
	b, _ := NewOpenAICompat("p", "custom", srv2.URL, "k", StructPrompt)
	_, err = b.Complete(context.Background(), Request{Model: "m", User: "x"})
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 429 || ae.RetryAfter != 7*time.Second || !ae.Retryable() {
		t.Fatalf("err = %v (%+v)", err, ae)
	}
	if (&APIError{Status: 401}).Retryable() || (&APIError{Status: 402}).Retryable() || !(&APIError{Status: 503}).Retryable() {
		t.Error("retryable classification wrong")
	}
}

func TestOpenAICompat_RemoteNeedsHTTPS(t *testing.T) {
	a, err := NewOpenAICompat("p", "custom", "http://example.com/v1", "k", StructPrompt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Complete(context.Background(), Request{Model: "m", User: "x"}); err == nil {
		t.Fatal("plain HTTP to a remote host must be refused")
	}
	if _, err := NewOpenAICompat("p", "", "", "", ""); err == nil {
		t.Fatal("empty base URL must error")
	}
}

func TestAnthropic(t *testing.T) {
	var gotKey, gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath, gotAuth = r.Header.Get("X-Api-Key"), r.URL.Path, r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"m1","type":"message","role":"assistant","model":"claude-test","stop_reason":"end_turn",
			"content":[{"type":"text","text":"{\"name\":\"x\",\"kind\":\"a\",\"tags\":[]}"}],
			"usage":{"input_tokens":20,"output_tokens":9,"cache_read_input_tokens":4,"cache_creation_input_tokens":0}}`)
	}))
	defer srv.Close()
	a := NewAnthropic("anth", srv.URL, "ak-test")
	resp, err := a.Complete(context.Background(), Request{Model: "claude-haiku-4-5", System: "sys", User: "hi", Schema: json.RawMessage(testSchema), MaxTokens: 50})
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "" {
		t.Errorf("unexpected Authorization header %q", gotAuth)
	}
	if gotKey != "ak-test" || !strings.HasSuffix(gotPath, "/v1/messages") {
		t.Errorf("key=%q path=%q", gotKey, gotPath)
	}
	oc, _ := gotBody["output_config"].(map[string]any)
	format, _ := oc["format"].(map[string]any)
	if format["type"] != "json_schema" || format["schema"] == nil {
		t.Errorf("output_config = %v", oc)
	}
	if gotBody["max_tokens"] == nil || gotBody["system"] == nil {
		t.Errorf("body = %v", gotBody)
	}
	if resp.Usage.In != 20 || resp.Usage.Out != 9 || resp.Usage.CachedIn != 4 || !strings.Contains(resp.Text, "name") {
		t.Errorf("resp = %+v", resp)
	}
}

func TestAnthropic_Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(529)
		io.WriteString(w, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)
	}))
	defer srv.Close()
	_, err := NewAnthropic("a", srv.URL, "k").Complete(context.Background(), Request{Model: "m", User: "x"})
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 529 || !ae.Retryable() {
		t.Fatalf("err = %v", err)
	}
}

// fakeCLI writes an executable shell script that records its arguments and
// environment and prints the given stdout.
func fakeCLI(t *testing.T, name, stdout string, exit int) (path, argsFile string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake CLI")
	}
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args.txt")
	script := "#!/bin/sh\n" +
		"for a in \"$@\"; do printf '%s\\n' \"$a\" >> '" + argsFile + "'; done\n" +
		"printf 'ENV_API_KEY=%s\\n' \"$ANTHROPIC_API_KEY\" >> '" + argsFile + "'\n" +
		"cat > '" + argsFile + ".stdin'\n" +
		"cat <<'EOF'\n" + stdout + "\nEOF\n" +
		"exit " + itoa(exit) + "\n"
	path = filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, argsFile
}

func TestCLIClaude(t *testing.T) {
	out := `{"type":"result","subtype":"success","is_error":false,"result":"ignored","structured_output":{"name":"x","kind":"a","tags":[]},
	"total_cost_usd":0.0042,"usage":{"input_tokens":30,"output_tokens":12,"cache_read_input_tokens":5,"cache_creation_input_tokens":2},
	"modelUsage":{"claude-haiku-4-5":{}}}`
	path, argsFile := fakeCLI(t, "claude", out, 0)
	t.Setenv("ANTHROPIC_API_KEY", "must-not-leak")
	c := &CLI{PID: "cc", K: KindCLIClaude, Path: path}
	resp, err := c.Complete(context.Background(), Request{Model: "haiku", System: "be brief", User: "the prompt", Schema: json.RawMessage(testSchema)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Text, `"name":"x"`) || resp.Usage.In != 32 || resp.Usage.Out != 12 || resp.Usage.CachedIn != 5 || resp.Model != "claude-haiku-4-5" {
		t.Errorf("resp = %+v", resp)
	}
	args, _ := os.ReadFile(argsFile)
	a := string(args)
	for _, want := range []string{"-p", "--output-format\njson", "--model\nhaiku", "--tools\n\n", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence", "--system-prompt\nbe brief", "--json-schema\n"} {
		if !strings.Contains(a, want) {
			t.Errorf("args missing %q:\n%s", want, a)
		}
	}
	if !strings.Contains(a, "ENV_API_KEY=\n") {
		t.Errorf("ANTHROPIC_API_KEY leaked into the child env:\n%s", a)
	}
	stdin, _ := os.ReadFile(argsFile + ".stdin")
	if string(stdin) != "the prompt" {
		t.Errorf("stdin = %q", stdin)
	}
}

func TestCLIClaude_IsErrorAndArrayForm(t *testing.T) {
	path, _ := fakeCLI(t, "claude", `{"type":"result","is_error":true,"result":"Not logged in - please run /login"}`, 0)
	_, err := (&CLI{PID: "cc", K: KindCLIClaude, Path: path}).Complete(context.Background(), Request{User: "x"})
	if err == nil || !strings.Contains(err.Error(), "Not logged in") || isRetryable(err) {
		t.Fatalf("err = %v (retryable=%v)", err, isRetryable(err))
	}
	path2, _ := fakeCLI(t, "claude", `[{"type":"system"},{"type":"result","is_error":false,"result":"hello"}]`, 0)
	resp, err := (&CLI{PID: "cc", K: KindCLIClaude, Path: path2}).Complete(context.Background(), Request{User: "x"})
	if err != nil || resp.Text != "hello" {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}

func TestCLIVibe(t *testing.T) {
	path, argsFile := fakeCLI(t, "vibe", `[{"role":"user","content":"q"},{"role":"assistant","content":"{\"name\":\"v\",\"kind\":\"b\",\"tags\":[]}"}]`, 0)
	c := &CLI{PID: "vv", K: KindCLIVibe, Path: path}
	resp, err := c.Complete(context.Background(), Request{System: "sys", User: "prompt"})
	if err != nil || !strings.Contains(resp.Text, `"name":"v"`) {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	args, _ := os.ReadFile(argsFile)
	for _, want := range []string{"--prompt-file", "--output\njson", "--max-turns\n1", "--workdir", "--system-prompt-file"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("args missing %q:\n%s", want, args)
		}
	}
}

func TestCLIOpenCode(t *testing.T) {
	path, _ := fakeCLI(t, "opencode", "{\"type\":\"step_start\"}\n{\"type\":\"text\",\"part\":{\"text\":\"{\\\"a\\\":\"}}\n{\"type\":\"text\",\"part\":{\"text\":\"1}\"}}", 0)
	resp, err := (&CLI{PID: "oc", K: KindCLIOpenCode, Path: path}).Complete(context.Background(), Request{User: "q"})
	if err != nil || resp.Text != `{"a":1}` {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}

func TestCLITimeoutKills(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "claude")
	os.WriteFile(p, []byte("#!/bin/sh\nexec sleep 30\n"), 0o755)
	start := time.Now()
	_, err := (&CLI{PID: "cc", K: KindCLIClaude, Path: p}).Complete(context.Background(), Request{User: "x", Timeout: 300 * time.Millisecond})
	if err == nil || time.Since(start) > 10*time.Second {
		t.Fatalf("err=%v elapsed=%v", err, time.Since(start))
	}
}

func TestFindBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "mytool")
	os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	if got, ok := FindBinary("mytool", p); !ok || got != p {
		t.Errorf("override: %q %v", got, ok)
	}
	if _, ok := FindBinary("definitely-not-installed-xyz", ""); ok {
		t.Error("must not find a missing binary")
	}
	if _, ok := FindBinary("x", filepath.Join(dir, "nope")); ok {
		t.Error("missing override must not be found")
	}
	infos := DetectCLIs()
	if len(infos) != len(cliOrder) || infos[0].Notice != CLISubscriptionNotice || infos[0].Kind != KindCLIClaude {
		t.Errorf("infos = %+v", infos)
	}
}
