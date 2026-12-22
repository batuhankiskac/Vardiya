package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// fakeCLIEnv is like fakeCLI but also dumps the full child environment to
// <argsFile>.env, so env-stripping can be checked for any variable. Extra
// script lines (e.g. branching on arguments) run before the canned output.
func fakeCLIEnv(t *testing.T, name, stdout string, exit int, extra string) (path, argsFile string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake CLI")
	}
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args.txt")
	script := "#!/bin/sh\n" +
		"for a in \"$@\"; do printf '%s\\n' \"$a\" >> '" + argsFile + "'; done\n" +
		"env > '" + argsFile + ".env'\n" +
		"pwd > '" + argsFile + ".pwd'\n" +
		"cat > '" + argsFile + ".stdin'\n" +
		extra +
		"cat <<'EOF'\n" + stdout + "\nEOF\n" +
		"exit " + itoa(exit) + "\n"
	path = filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, argsFile
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, _ := os.ReadFile(p)
	return string(b)
}

func wantArgs(t *testing.T, args string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(args, w) {
			t.Errorf("args missing %q:\n%s", w, args)
		}
	}
}

func denyArgs(t *testing.T, args string, deny ...string) {
	t.Helper()
	for _, d := range deny {
		for _, line := range strings.Split(args, "\n") {
			if line == d {
				t.Errorf("args must not contain %q:\n%s", d, args)
			}
		}
	}
}

const codexOK = `{"type":"thread.started","thread_id":"t1"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"{\"name\":\"x\",\"kind\":\"a\",\"tags\":[]}"}}
{"type":"turn.completed","usage":{"input_tokens":100,"cached_input_tokens":40,"output_tokens":15}}`

func TestCLICodex(t *testing.T) {
	path, argsFile := fakeCLIEnv(t, "codex", codexOK, 0, "")
	c := &CLI{PID: "cx", K: KindCLICodex, Path: path, Env: []string{"PATH=/usr/bin:/bin", "OPENAI_API_KEY=sk-leak", "codex_api_key=leak2", "KEEP=1"}}
	resp, err := c.Complete(context.Background(), Request{Model: "gpt-5.6-luna", System: "sys", User: "the prompt", Schema: json.RawMessage(testSchema)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Text, `"name":"x"`) || resp.Usage.In != 60 || resp.Usage.CachedIn != 40 || resp.Usage.Out != 15 {
		t.Errorf("resp = %+v", resp)
	}
	if !c.NativeSchema() {
		t.Error("codex enforces --output-schema natively")
	}
	args := readFile(t, argsFile)
	wantArgs(t, args, "exec\n", "--skip-git-repo-check", "--ephemeral", "--ignore-user-config", "--ignore-rules",
		"--sandbox\nread-only", "--json", "--model\ngpt-5.6-luna", "--output-schema\n", "--cd\n")
	if !strings.HasSuffix(strings.TrimSpace(args), "\n-") {
		t.Errorf("prompt must be read from stdin ('-' last):\n%s", args)
	}
	denyArgs(t, args, "--dangerously-bypass-approvals-and-sandbox", "--approve-for-me", "danger-full-access")
	if got := readFile(t, argsFile+".stdin"); got != "sys\n\nthe prompt" {
		t.Errorf("stdin = %q", got)
	}
	env := readFile(t, argsFile+".env")
	if strings.Contains(env, "sk-leak") || strings.Contains(env, "leak2") || !strings.Contains(env, "KEEP=1") {
		t.Errorf("env not filtered:\n%s", env)
	}
}

func TestCLICodex_SchemaFallbackAndErrors(t *testing.T) {
	// First call (with --output-schema) fails with the strict-schema error,
	// the retry (without it) succeeds and must carry the schema in the prompt.
	failing := `{"type":"error","message":"{\"error\":{\"message\":\"Invalid schema for response_format\",\"code\":\"invalid_json_schema\"}}"}
{"type":"turn.failed","error":{"message":"Invalid schema"}}`
	extra := "case \"$*\" in *--output-schema*) printf '%s\\n' '" + strings.ReplaceAll(failing, "'", "'\\''") + "'; exit 1;; esac\n"
	path, argsFile := fakeCLIEnv(t, "codex", codexOK, 0, extra)
	resp, err := (&CLI{PID: "cx", K: KindCLICodex, Path: path}).Complete(context.Background(), Request{User: "q", Schema: json.RawMessage(testSchema)})
	if err != nil || !strings.Contains(resp.Text, `"name"`) {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if stdin := readFile(t, argsFile+".stdin"); !strings.Contains(stdin, "JSON Schema") {
		t.Errorf("fallback prompt lacks schema instruction: %q", stdin)
	}

	path2, _ := fakeCLIEnv(t, "codex", `{"type":"error","message":"You've hit your usage limit."}`, 1, "")
	_, err = (&CLI{PID: "cx", K: KindCLICodex, Path: path2}).Complete(context.Background(), Request{User: "q"})
	if err == nil || isRetryable(err) || !strings.Contains(err.Error(), "usage limit") {
		t.Fatalf("err = %v (retryable=%v)", err, isRetryable(err))
	}
}

func TestCLIAgy(t *testing.T) {
	out := `{"event":"init","conversation_id":"c1","init":{"model":"gemini-helium-low"}}
{"event":"step_update","step_update":{"text_delta":"x"}}
{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"{\"name\":\"x\"}\n","structured_output":{"name":"x","kind":"a","tags":[]},"usage":{"input_tokens":120,"output_tokens":9,"cache_read_tokens":20}}}`
	path, argsFile := fakeCLIEnv(t, "agy", out, 0, "")
	c := &CLI{PID: "ag", K: KindCLIAgy, Path: path, Env: []string{"PATH=/usr/bin:/bin", "GEMINI_API_KEY=leak", "GOOGLE_API_KEY=leak", "KEEP=1"}}
	resp, err := c.Complete(context.Background(), Request{Model: "gemini-helium-low", System: "sys", User: "the prompt", Schema: json.RawMessage(testSchema)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Text, `"kind":"a"`) || resp.Usage.In != 100 || resp.Usage.CachedIn != 20 || resp.Usage.Out != 9 {
		t.Errorf("resp = %+v", resp)
	}
	args := readFile(t, argsFile)
	wantArgs(t, args, "--input-format\nstream-json", "--output-format\nstream-json", "--disable-slash-commands", "--sandbox",
		"--settings\n"+agySettings+"\n", "--print-timeout\n", "--model\ngemini-helium-low", "--json-schema\n", "--print=\n")
	denyArgs(t, args, "--dangerously-skip-permissions", "auto")
	var ev struct {
		Event   string `json:"event"`
		Message struct {
			Role, Content string
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(readFile(t, argsFile+".stdin")), &ev); err != nil || ev.Event != "user" || ev.Message.Content != "sys\n\nthe prompt" {
		t.Errorf("stdin event = %+v err=%v", ev, err)
	}
	if env := readFile(t, argsFile+".env"); strings.Contains(env, "leak") || !strings.Contains(env, "KEEP=1") {
		t.Errorf("env not filtered:\n%s", env)
	}

	// A failed run reports status ERROR inside the result.
	path2, _ := fakeCLIEnv(t, "agy", `{"event":"result","result":{"status":"ERROR","error":"please sign in first"}}`, 1, "")
	_, err = (&CLI{PID: "ag", K: KindCLIAgy, Path: path2}).Complete(context.Background(), Request{User: "q"})
	if err == nil || isRetryable(err) || !strings.Contains(err.Error(), "sign in") {
		t.Fatalf("err = %v", err)
	}
}

func TestCLIGemini(t *testing.T) {
	out := "Loaded cached credentials.\n" + `{"response":"{\"a\":1}","stats":{"models":{"gemini-flash":{"tokens":{"prompt":50,"candidates":7,"cached":10}}}}}`
	path, argsFile := fakeCLIEnv(t, "gemini", out, 0, "")
	c := &CLI{PID: "gm", K: KindCLIGemini, Path: path, Env: []string{"PATH=/usr/bin:/bin", "GEMINI_API_KEY=leak", "GOOGLE_GENAI_USE_VERTEXAI=true", "KEEP=1"}}
	resp, err := c.Complete(context.Background(), Request{Model: "flash", User: "the prompt"})
	if err != nil || resp.Text != `{"a":1}` || resp.Model != "gemini-flash" || resp.Usage.In != 40 || resp.Usage.Out != 7 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	args := readFile(t, argsFile)
	wantArgs(t, args, "-p\n"+stdinTrailer, "--output-format\njson", "--approval-mode\nplan", "--model\nflash")
	denyArgs(t, args, "--yolo", "yolo", "auto_edit")
	if got := readFile(t, argsFile+".stdin"); got != "the prompt" {
		t.Errorf("stdin = %q", got)
	}
	if env := readFile(t, argsFile+".env"); strings.Contains(env, "leak") || strings.Contains(env, "VERTEXAI") {
		t.Errorf("env not filtered:\n%s", env)
	}
	path2, _ := fakeCLIEnv(t, "gemini", `{"error":{"type":"AuthError","message":"Please login first"}}`, 1, "")
	if _, err := (&CLI{PID: "gm", K: KindCLIGemini, Path: path2}).Complete(context.Background(), Request{User: "q"}); err == nil || isRetryable(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestCLICopilot(t *testing.T) {
	path, argsFile := fakeCLIEnv(t, "copilot", `{"a":1}`, 0, "")
	c := &CLI{PID: "cp", K: KindCLICopilot, Path: path, Env: []string{"PATH=/usr/bin:/bin", "GH_TOKEN=keep-me"}}
	resp, err := c.Complete(context.Background(), Request{Model: "gpt-x", System: "s", User: "u"})
	if err != nil || resp.Text != `{"a":1}` {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	args := readFile(t, argsFile)
	wantArgs(t, args, "-s\n", "--no-ask-user", "--model\ngpt-x")
	denyArgs(t, args, "-p", "--allow-all-tools", "--allow-all", "--yolo")
	if got := readFile(t, argsFile+".stdin"); got != "s\n\nu" {
		t.Errorf("stdin = %q", got)
	}
	// The Copilot token is the subscription itself, so it is passed through.
	if env := readFile(t, argsFile+".env"); !strings.Contains(env, "GH_TOKEN=keep-me") {
		t.Errorf("GH_TOKEN must be kept:\n%s", env)
	}
	path2, _ := fakeCLIEnv(t, "copilot", "", 1, "echo 'Error: not logged in' >&2\n")
	if _, err := (&CLI{PID: "cp", K: KindCLICopilot, Path: path2}).Complete(context.Background(), Request{User: "q"}); err == nil || isRetryable(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestCLIQwen(t *testing.T) {
	out := `[{"type":"system","subtype":"init"},{"type":"assistant","message":{}},{"type":"result","subtype":"success","is_error":false,"result":"{\"a\":2}","usage":{"input_tokens":30,"output_tokens":4}}]`
	path, argsFile := fakeCLIEnv(t, "qwen", out, 0, "")
	c := &CLI{PID: "qw", K: KindCLIQwen, Path: path, Env: []string{"PATH=/usr/bin:/bin", "OPENAI_API_KEY=leak", "OPENAI_BASE_URL=https://leak", "KEEP=1"}}
	resp, err := c.Complete(context.Background(), Request{User: "the prompt"})
	if err != nil || resp.Text != `{"a":2}` || resp.Usage.In != 30 || resp.Usage.Out != 4 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	args := readFile(t, argsFile)
	wantArgs(t, args, "-p\n", "--output-format\njson", "--approval-mode\nplan")
	denyArgs(t, args, "--yolo", "-y", "yolo", "auto")
	if env := readFile(t, argsFile+".env"); strings.Contains(env, "leak") || !strings.Contains(env, "KEEP=1") {
		t.Errorf("env not filtered:\n%s", env)
	}
	path2, _ := fakeCLIEnv(t, "qwen", `[{"type":"result","is_error":true,"result":"Qwen OAuth: login required"}]`, 1, "")
	if _, err := (&CLI{PID: "qw", K: KindCLIQwen, Path: path2}).Complete(context.Background(), Request{User: "q"}); err == nil || isRetryable(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestCLIGrok(t *testing.T) {
	out := `{"text":"{\"a\":3}","stopReason":"end_turn","sessionId":"s","usage":{"input_tokens":12,"output_tokens":5},"total_cost_usd":0.001}`
	path, argsFile := fakeCLIEnv(t, "grok", out, 0, "")
	c := &CLI{PID: "gk", K: KindCLIGrok, Path: path, Env: []string{"PATH=/usr/bin:/bin", "XAI_API_KEY=leak", "KEEP=1"}}
	resp, err := c.Complete(context.Background(), Request{Model: "grok-4.6", System: "s", User: "u"})
	if err != nil || resp.Text != `{"a":3}` || resp.Usage.In != 12 || resp.Usage.Out != 5 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	args := readFile(t, argsFile)
	wantArgs(t, args, "--no-auto-update", "--prompt-file\n", "--output-format\njson", "--cwd\n", "--disallowed-tools\nrun_terminal_cmd", "--model\ngrok-4.6")
	denyArgs(t, args, "--always-approve", "--yolo")
	if env := readFile(t, argsFile+".env"); strings.Contains(env, "leak") || !strings.Contains(env, "KEEP=1") {
		t.Errorf("env not filtered:\n%s", env)
	}
	path2, _ := fakeCLIEnv(t, "grok", `{"type":"error","message":"unauthorized: run grok login"}`, 1, "")
	if _, err := (&CLI{PID: "gk", K: KindCLIGrok, Path: path2}).Complete(context.Background(), Request{User: "q"}); err == nil || isRetryable(err) {
		t.Fatalf("err = %v", err)
	}
}

// Every CLI runs in a fresh empty temp dir that is removed afterwards.
func TestCLIRunsInEmptyTempDir(t *testing.T) {
	path, argsFile := fakeCLIEnv(t, "copilot", "ok", 0, "ls -A > '"+filepath.Join(t.TempDir(), "ls.txt")+"'\n")
	if _, err := (&CLI{PID: "cp", K: KindCLICopilot, Path: path}).Complete(context.Background(), Request{User: "q"}); err != nil {
		t.Fatal(err)
	}
	dir := strings.TrimSpace(readFile(t, argsFile+".pwd"))
	if !strings.Contains(filepath.Base(dir), "vardiya-cli-") {
		t.Errorf("cwd = %q", dir)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("temp dir %q not removed", dir)
	}
}

func TestChildEnvStripsPerKind(t *testing.T) {
	base := []string{"ANTHROPIC_API_KEY=a", "OPENAI_API_KEY=o", "XAI_API_KEY=x", "GEMINI_API_KEY=g", "PATH=/bin"}
	has := func(env []string, name string) bool {
		for _, kv := range env {
			if strings.HasPrefix(kv, name+"=") {
				return true
			}
		}
		return false
	}
	cases := map[Kind][]string{
		KindCLIClaude: {"ANTHROPIC_API_KEY"},
		KindCLICodex:  {"OPENAI_API_KEY"},
		KindCLIQwen:   {"OPENAI_API_KEY"},
		KindCLIGrok:   {"XAI_API_KEY"},
		KindCLIGemini: {"GEMINI_API_KEY"},
		KindCLIAgy:    {"GEMINI_API_KEY"},
	}
	for k, stripped := range cases {
		env := childEnv(k, base)
		for _, s := range stripped {
			if has(env, s) {
				t.Errorf("%s: %s not stripped", k, s)
			}
		}
		if !has(env, "PATH") {
			t.Errorf("%s: PATH dropped", k)
		}
	}
	// A CLI only loses its own billing variables.
	if env := childEnv(KindCLIClaude, base); !has(env, "OPENAI_API_KEY") {
		t.Error("claude must keep OPENAI_API_KEY")
	}
}

func TestCLIKindsConsistent(t *testing.T) {
	if len(cliKinds) != len(cliOrder) {
		t.Fatalf("cliOrder (%d) and cliKinds (%d) differ", len(cliOrder), len(cliKinds))
	}
	for _, k := range cliOrder {
		s := cliKinds[k]
		if !k.IsCLI() || !strings.HasPrefix(string(k), "cli_") || s.Binary == "" || CLIBinary(k) != s.Binary {
			t.Errorf("bad CLI kind %s: %+v", k, s)
		}
		p, ok := PresetByID(s.Preset)
		if !ok || p.Kind != k || p.Group != GroupSubscription {
			t.Errorf("CLI %s has no matching subscription preset (%+v)", k, p)
		}
		if p.Concurrency < 1 || p.Concurrency > 2 {
			t.Errorf("CLI %s concurrency %d, want 1-2", k, p.Concurrency)
		}
		if _, err := NewCLI("x", k, "/definitely/missing/bin"); err == nil {
			t.Errorf("%s: missing override must fail", k)
		}
	}
	if KindOpenAI.IsCLI() || KindAnthropic.IsCLI() {
		t.Error("API kinds are not CLIs")
	}
}

func TestCLIVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	p := filepath.Join(t.TempDir(), "tool")
	os.WriteFile(p, []byte("#!/bin/sh\necho\necho 'tool 1.2.3'\n"), 0o755)
	if v := CLIVersion(p); v != "tool 1.2.3" {
		t.Errorf("version = %q", v)
	}
	if v := CLIVersion(filepath.Join(t.TempDir(), "nope")); v != "" {
		t.Errorf("missing binary version = %q", v)
	}
}

var reTurkishHint = regexp.MustCompile(`[çğıöşüÇĞİÖŞÜ]|\b(ve|ile|için|yok|gerekir|yaz|alan|kullanır|değil|seç)\b`)

func TestPresetsTable(t *testing.T) {
	ids := map[string]bool{}
	groupRank := map[string]int{}
	for i, g := range PresetGroups {
		groupRank[g.ID] = i
	}
	last := -1
	for _, p := range Presets {
		if p.ID == "" || ids[p.ID] {
			t.Errorf("empty or duplicate preset id %q", p.ID)
		}
		ids[p.ID] = true
		rank, ok := groupRank[p.Group]
		if !ok {
			t.Errorf("%s: unknown group %q", p.ID, p.Group)
		}
		if rank < last {
			t.Errorf("%s: presets must be sorted by group (%s after a later group)", p.ID, p.Group)
		}
		last = rank
		switch {
		case p.Kind.IsCLI():
			if p.Group != GroupSubscription || p.BaseURL != "" || p.NeedsKey {
				t.Errorf("%s: CLI preset fields wrong: %+v", p.ID, p)
			}
		case p.Kind == KindOpenAI:
			u, err := url.Parse(p.BaseURL)
			if err != nil || u.Host == "" {
				t.Errorf("%s: bad base URL %q", p.ID, p.BaseURL)
			}
			if p.Local {
				if u.Scheme != "http" || !strings.HasPrefix(u.Host, "localhost") || p.Group != GroupLocal || p.NeedsKey {
					t.Errorf("%s: local preset fields wrong", p.ID)
				}
			} else if u.Scheme != "https" || !p.NeedsKey || p.Group != GroupAPI {
				t.Errorf("%s: remote preset must be https + key + api group", p.ID)
			}
		case p.Kind == KindAnthropic:
			if p.Group != GroupAPI {
				t.Errorf("%s: group %q", p.ID, p.Group)
			}
		default:
			t.Errorf("%s: unknown kind %q", p.ID, p.Kind)
		}
		switch p.StructMode {
		case StructSchema, StructJSONObject, StructPrompt:
		default:
			t.Errorf("%s: struct mode %q", p.ID, p.StructMode)
		}
		if p.Concurrency < 1 || p.Concurrency > 16 {
			t.Errorf("%s: concurrency %d", p.ID, p.Concurrency)
		}
		if p.Note != "" && (!reTurkishHint.MatchString(p.Note) || len([]rune(p.Note)) > 140) {
			t.Errorf("%s: note must be short Turkish text: %q", p.ID, p.Note)
		}
		if p.Plan && p.Note == "" {
			t.Errorf("%s: plan-key presets need a ToS note", p.ID)
		}
	}
	// Local presets stay as they are (no new local presets).
	n := 0
	for _, p := range Presets {
		if p.Local {
			n++
		}
	}
	if n != 2 {
		t.Errorf("local presets = %d, want 2 (ollama, lmstudio)", n)
	}
	if _, ok := EstimateCost("opencode_go", "gpt-6-luna", Usage{In: 1000}); ok {
		t.Error("plan presets must not report a dollar cost")
	}
	if c, ok := EstimateCost("openai", "gpt-6-luna", Usage{In: 1_000_000, Out: 1_000_000}); !ok || c < 0.59 || c > 0.61 {
		t.Errorf("gpt-6-luna cost = %v %v", c, ok)
	}
}

func TestOpenAICompat_UserAgentAndOpenCodeSession(t *testing.T) {
	var ua, sess string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua, sess = r.Header.Get("User-Agent"), r.Header.Get("x-opencode-session")
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, openaiOK)
	}))
	defer srv.Close()
	a, _ := NewOpenAICompat("p", "opencode_go", srv.URL, "k", StructPrompt)
	if _, err := a.Complete(context.Background(), Request{Model: "kimi-k3", User: "x"}); err != nil {
		t.Fatal(err)
	}
	if ua != UserAgent || !strings.HasPrefix(sess, "vardiya-") {
		t.Errorf("ua=%q session=%q", ua, sess)
	}
	b, _ := NewOpenAICompat("p", "openai", srv.URL, "k", StructPrompt)
	if _, err := b.Complete(context.Background(), Request{Model: "m", User: "x"}); err != nil {
		t.Fatal(err)
	}
	if sess != "" {
		t.Errorf("non-OpenCode preset sent session header %q", sess)
	}
}

func TestOpenCodeGoUsage(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		io.WriteString(w, `{"usage":{"rolling":{"status":"ok","percent":12,"resetsAt":"2026-12-19T20:00:00Z"},
			"weekly":{"status":"rate-limited","percent":100,"resetsAt":"2026-12-21T00:00:00Z"},
			"monthly":{"status":"ok","percent":40,"resetsAt":"2027-01-01T00:00:00Z"}}}`)
	}))
	defer srv.Close()
	old := openCodeGoUsageURL
	openCodeGoUsageURL = srv.URL
	defer func() { openCodeGoUsageURL = old }()
	s, err := OpenCodeGoUsage(context.Background(), srv.Client(), "go-key")
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer go-key" || s != "Kota kullanımı: 5 saat %12 · hafta %100 (sınırda) · ay %40" {
		t.Errorf("auth=%q s=%q", auth, s)
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer srv2.Close()
	openCodeGoUsageURL = srv2.URL
	if _, err := OpenCodeGoUsage(context.Background(), srv2.Client(), "k"); err == nil {
		t.Error("403 must be an error")
	}
}
