package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/procutil"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// CLI adapters spawn the user's own coding-agent CLI in a throwaway empty
// directory. They never read the CLI's credential files; the CLI uses the
// user's login (subscription) itself. Tools are disabled wherever the CLI
// allows it, because the prompt contains untrusted job-posting text.

// SubscriptionNotice is shown next to every CLI provider in the UI.
func SubscriptionNotice() string { return i18n.L("llm.cliNotice") }

// CLIInfo describes a CLI provider found (or not) on this machine.
type CLIInfo struct {
	Kind      Kind   `json:"kind"`
	Name      string `json:"name"`
	Binary    string `json:"binary"`
	Path      string `json:"path"`
	Found     bool   `json:"found"`
	Version   string `json:"version"` // first line of `<binary> --version`, "" if unknown
	Optional  bool   `json:"optional"`
	Notice    string `json:"notice"`
	Preset    string `json:"preset"`
	Unchecked string `json:"unchecked"` // what has not been verified, if anything (message text in DetectCLIs output, a message key inside CLISpecs)
}

// cliKind is the static description of one CLI adapter. It is data only
// (no function values) so that Kind.IsCLI and childEnv can read it without
// creating a package initialisation cycle; Complete dispatches with a switch.
type cliKind struct {
	Name      string
	Binary    string
	Preset    string
	Optional  bool
	Unchecked string
	// Native: the adapter enforces Request.Schema itself (CLI schema flag).
	Native bool
	// StripEnv lists environment variables removed from the child process
	// because they would switch the CLI from the user's subscription login
	// to pay-as-you-go API billing (or to another account), or approve tools.
	StripEnv []string
}

// cliKinds holds every CLI adapter. Flags of each run* function were checked
// against the CLI's official docs or `--help` (Dec 2026); see docs/SPEC.md.
var cliKinds = map[Kind]cliKind{
	KindCLIClaude: {Name: "Claude Code", Binary: "claude", Preset: "cli_claude", Native: true,
		StripEnv: []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"}},
	KindCLICodex: {Name: "OpenAI Codex", Binary: "codex", Preset: "cli_codex", Native: true,
		StripEnv: []string{"OPENAI_API_KEY", "CODEX_API_KEY"}},
	KindCLIAgy: {Name: "Antigravity", Binary: "agy", Preset: "cli_agy", Native: true,
		StripEnv: []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"}},
	KindCLIGemini: {Name: "Gemini CLI", Binary: "gemini", Preset: "cli_gemini", Optional: true,
		Unchecked: "llm.unchecked.notInstalled",
		StripEnv:  []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_APPLICATION_CREDENTIALS", "GEMINI_CLI_TRUST_WORKSPACE"}},
	KindCLICopilot: {Name: "GitHub Copilot CLI", Binary: "copilot", Preset: "cli_copilot", Optional: true,
		Unchecked: "llm.unchecked.notInstalled",
		StripEnv:  []string{"COPILOT_ALLOW_ALL", "COPILOT_ASSISTED_APPROVAL"}},
	KindCLIQwen: {Name: "Qwen Code", Binary: "qwen", Preset: "cli_qwen", Optional: true,
		Unchecked: "llm.unchecked.notInstalled",
		StripEnv:  []string{"OPENAI_API_KEY", "OPENAI_BASE_URL", "OPENAI_MODEL"}},
	KindCLIGrok: {Name: "Grok Build", Binary: "grok", Preset: "cli_grok", Optional: true,
		Unchecked: "llm.unchecked.notInstalled",
		StripEnv:  []string{"XAI_API_KEY"}},
	KindCLIVibe:     {Name: "Mistral Vibe", Binary: "vibe", Preset: "cli_vibe", Unchecked: "llm.unchecked.vibeJSON"},
	KindCLIOpenCode: {Name: "OpenCode", Binary: "opencode", Preset: "cli_opencode", Optional: true, Unchecked: "llm.unchecked.optional"},
}

// cliOrder is the display / detection order of CLIKinds.
var cliOrder = []Kind{KindCLIClaude, KindCLICodex, KindCLIAgy, KindCLIGemini, KindCLICopilot,
	KindCLIQwen, KindCLIGrok, KindCLIVibe, KindCLIOpenCode}

// CLISpecs are the known CLI providers, in display order.
var CLISpecs = func() []CLIInfo {
	out := make([]CLIInfo, 0, len(cliOrder))
	for _, k := range cliOrder {
		s := cliKinds[k]
		out = append(out, CLIInfo{Kind: k, Name: s.Name, Binary: s.Binary, Preset: s.Preset, Optional: s.Optional, Unchecked: s.Unchecked})
	}
	return out
}()

// CLIBinary returns the executable name of a CLI kind ("" if not a CLI).
func CLIBinary(k Kind) string { return cliKinds[k].Binary }

// FindBinary resolves a CLI binary: an explicit override first, then PATH,
// then the usual install dirs (a GUI app started from Finder does not see the
// PATH of the user's shell).
func FindBinary(name, override string) (string, bool) {
	if override != "" {
		if st, err := os.Stat(override); err == nil && !st.IsDir() {
			return override, true
		}
		return "", false
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, true
	}
	dirs := installDirs()
	if runtime.GOOS == "windows" {
		if ad := os.Getenv("APPDATA"); ad != "" {
			dirs = append(dirs, filepath.Join(ad, "npm"))
		}
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			dirs = append(dirs, filepath.Join(la, "Programs", name))
		}
	}
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".cmd", ".bat", ""}
	}
	for _, d := range dirs {
		for _, e := range exts {
			p := filepath.Join(d, name+e)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, true
			}
		}
	}
	return "", false
}

// installDirs are the usual places of command-line programs outside Windows.
func installDirs() []string {
	dirs := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home, _ := os.UserHomeDir(); home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, ".opencode", "bin"),
			filepath.Join(home, ".npm-global", "bin"), filepath.Join(home, "go", "bin"), filepath.Join(home, ".bun", "bin"))
	}
	return dirs
}

// withPath adds the folder of program and the usual ones to the end of PATH. Many
// of the CLIs are scripts for "node", which a GUI app started from Finder does
// not find. On Windows such an app has the PATH of the user.
func withPath(env []string, program string) []string {
	if runtime.GOOS == "windows" {
		return env
	}
	path := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	dirs := filepath.SplitList(path)
	for _, d := range append([]string{filepath.Dir(program)}, installDirs()...) {
		if filepath.IsAbs(d) && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return append(slices.Clip(env), "PATH="+strings.Join(dirs, string(os.PathListSeparator))) // the last one counts
}

// DetectCLIs reports which known CLIs are installed, with their version.
// Version probes run in parallel and are cached per binary path + mtime, so
// repeated Settings snapshots stay cheap.
func DetectCLIs() []CLIInfo {
	out := make([]CLIInfo, len(CLISpecs))
	var wg sync.WaitGroup
	for i, s := range CLISpecs {
		s.Notice = SubscriptionNotice()
		if s.Unchecked != "" { // CLISpecs holds the message key; resolve per call so a language switch applies
			s.Unchecked = i18n.L(s.Unchecked)
		}
		s.Path, s.Found = FindBinary(s.Binary, "")
		out[i] = s
		if s.Found {
			wg.Add(1)
			go func(i int, p string) {
				defer wg.Done()
				out[i].Version = CLIVersion(p)
			}(i, s.Path)
		}
	}
	wg.Wait()
	return out
}

var versionCache sync.Map // "path|mtime" -> version string

// CLIVersion runs `<path> --version` (4 s limit) and returns its first
// non-empty output line, clipped. Failures yield "".
func CLIVersion(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	key := path + "|" + st.ModTime().String()
	if v, ok := versionCache.Load(key); ok {
		return v.(string)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := procutil.Quiet(exec.CommandContext(ctx, path, "--version"))
	cmd.Dir = os.TempDir()
	cmd.Env = withPath(os.Environ(), path)
	cmd.WaitDelay = time.Second
	b, _ := cmd.CombinedOutput()
	v := ""
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			v = line
			break
		}
	}
	if r := []rune(v); len(r) > 60 {
		v = string(r[:60])
	}
	if ctx.Err() == nil {
		versionCache.Store(key, v)
	}
	return v
}

// CLI is a Provider backed by a local command-line agent.
type CLI struct {
	PID  string
	K    Kind
	Path string
	// Env overrides the child environment (tests). nil = filtered os.Environ.
	Env []string
	// OnRaw, if set, receives the raw stdout/stderr of every run (live
	// diagnostics in cmd/extractcheck; never used by the app).
	OnRaw func(stdout, stderr []byte)
}

// NewCLI builds a CLI provider; path may be empty to auto-detect.
func NewCLI(id string, kind Kind, path string) (*CLI, error) {
	spec, ok := cliKinds[kind]
	if !ok {
		return nil, fmt.Errorf("not a CLI kind: %s", kind)
	}
	bin := spec.Binary
	p, ok := FindBinary(bin, path)
	if !ok {
		return nil, i18n.NewError("llm.err.binaryNotFound", bin)
	}
	return &CLI{PID: id, K: kind, Path: p}, nil
}

func (c *CLI) ID() string { return c.PID }
func (c *CLI) Kind() Kind { return c.K }

// NativeSchema is true for CLIs with a schema flag (claude --json-schema,
// codex --output-schema, agy --json-schema).
func (c *CLI) NativeSchema() bool {
	return cliKinds[c.K].Native && (c.K == KindCLICodex || !c.isBatch())
}

// isBatch: npm installs a .cmd file on Windows. cmd.exe reads its arguments: a
// line break ends them, and quotes, <, > and & get another meaning. So a prompt
// or a schema cannot be an argument there.
func (c *CLI) isBatch() bool {
	p := c.Path
	if filepath.Ext(p) == "" {
		if found, err := exec.LookPath(p); err == nil { // Windows adds the ending
			p = found
		}
	}
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".cmd" || ext == ".bat"
}

func (c *CLI) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, ErrUnsupported
}

// childEnv drops variables that would silently change the billing path of
// the given CLI (e.g. ANTHROPIC_API_KEY makes `claude` bill the API instead
// of the subscription). Names compare case-insensitively (Windows).
func childEnv(kind Kind, base []string) []string {
	strip := cliKinds[kind].StripEnv
	out := make([]string, 0, len(base))
next:
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		for _, s := range strip {
			if strings.EqualFold(name, s) {
				continue next
			}
		}
		out = append(out, kv)
	}
	return out
}

// env is the child environment. Tests may set c.Env; the strip list is
// applied to it too so env-stripping tests exercise the real filter.
func (c *CLI) env() []string {
	if c.Env != nil {
		return childEnv(c.K, c.Env)
	}
	return childEnv(c.K, os.Environ())
}

func (c *CLI) Complete(ctx context.Context, r Request) (Response, error) {
	if r.Timeout <= 0 {
		r.Timeout = 3 * time.Minute
	}
	// The name may come from an imported backup.
	if strings.ContainsAny(r.Model, "&|<>^%!\"\r\n") && c.isBatch() {
		return Response{}, Permanent(i18n.NewError("llm.err.badModelName", r.Model))
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "vardiya-cli-*")
	if err != nil {
		return Response{}, err
	}
	defer os.RemoveAll(dir)

	start := time.Now()
	var resp Response
	switch c.K {
	case KindCLIClaude:
		resp, err = c.runClaude(ctx, r, dir)
	case KindCLIVibe:
		resp, err = c.runVibe(ctx, r, dir)
	case KindCLIOpenCode:
		resp, err = c.runOpenCode(ctx, r, dir)
	case KindCLICodex:
		resp, err = c.runCodex(ctx, r, dir)
	case KindCLIAgy:
		resp, err = c.runAgy(ctx, r, dir)
	case KindCLIGemini:
		resp, err = c.runGemini(ctx, r, dir)
	case KindCLICopilot:
		resp, err = c.runCopilot(ctx, r, dir)
	case KindCLIQwen:
		resp, err = c.runQwen(ctx, r, dir)
	case KindCLIGrok:
		resp, err = c.runGrok(ctx, r, dir)
	default:
		err = fmt.Errorf("unsupported CLI kind %s", c.K)
	}
	resp.Provider, resp.Duration = c.PID, time.Since(start)
	if resp.Model == "" {
		resp.Model = r.Model
	}
	return resp, err
}

// run executes the binary and returns stdout. A context deadline kills it.
func (c *CLI) run(ctx context.Context, dir string, stdin string, args ...string) (stdout, stderr []byte, err error) {
	cmd := procutil.KillTree(procutil.Quiet(exec.CommandContext(ctx, c.Path, args...)))
	cmd.Dir = dir
	cmd.Env = withPath(c.env(), c.Path)
	switch c.K {
	case KindCLIOpenCode:
		cmd.Env = append(cmd.Env, openCodeConfig)
	case KindCLIGemini:
		cmd.Env = append(cmd.Env, geminiTrust)
	}
	cmd.WaitDelay = 3 * time.Second
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	if c.OnRaw != nil {
		c.OnRaw(so.Bytes(), se.Bytes())
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return so.Bytes(), se.Bytes(), fmt.Errorf("%s: %w", filepath.Base(c.Path), ctxErr)
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // the program ended well; something it started still holds the output
	}
	return so.Bytes(), se.Bytes(), err
}

func tail(b []byte, n int) string {
	s := strings.TrimSpace(string(b))
	if len(s) > n {
		s = "…" + s[len(s)-n:]
	}
	return s
}

// --- Claude Code ---

type claudeResult struct {
	Type             string          `json:"type"`
	Subtype          string          `json:"subtype"`
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"`
	TotalCostUSD     float64         `json:"total_cost_usd"`
	Usage            struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	} `json:"usage"`
	ModelUsage map[string]json.RawMessage `json:"modelUsage"`
}

func (c *CLI) runClaude(ctx context.Context, r Request, dir string) (Response, error) {
	args := []string{"-p", "--output-format", "json", "--no-session-persistence",
		"--tools", "", "--strict-mcp-config", "--disable-slash-commands"}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	if r.System != "" && c.isBatch() {
		sf := filepath.Join(dir, "system.txt")
		if err := os.WriteFile(sf, []byte(r.System), 0o600); err != nil {
			return Response{}, err
		}
		args = append(args, "--system-prompt-file", sf)
	} else if r.System != "" {
		args = append(args, "--system-prompt", r.System)
	}
	if len(r.Schema) > 0 && c.NativeSchema() {
		args = append(args, "--json-schema", string(r.Schema))
	}
	so, se, err := c.run(ctx, dir, r.User, args...)
	res, perr := parseClaudeOutput(so)
	if perr != nil {
		if err != nil {
			return Response{}, fmt.Errorf("claude: %w: %s", err, tail(se, 300))
		}
		return Response{}, fmt.Errorf("claude: %w", perr)
	}
	// is_error is reported inside the JSON even with exit code 0 (not logged
	// in, usage limit reached ...), so it is checked first.
	if res.IsError {
		return Response{}, claudeError(res)
	}
	text := res.Result
	if len(res.StructuredOutput) > 0 && string(res.StructuredOutput) != "null" {
		text = string(res.StructuredOutput)
	}
	out := Response{Text: text, Usage: Usage{
		In:       res.Usage.InputTokens + res.Usage.CacheCreationInputTokens,
		Out:      res.Usage.OutputTokens,
		CachedIn: res.Usage.CacheReadInputTokens,
	}, CostUSD: res.TotalCostUSD}
	wrote := map[string]int{}
	for m, raw := range res.ModelUsage {
		var u struct {
			OutputTokens int `json:"outputTokens"`
		}
		_ = json.Unmarshal(raw, &u)
		wrote[m] = u.OutputTokens
	}
	out.Model = mainModel(wrote)
	return out, nil
}

// mainModel is the model that wrote most: some CLIs use a small one for side
// tasks of the same run.
func mainModel(wrote map[string]int) string {
	best := ""
	for m, n := range wrote {
		if best == "" || n > wrote[best] || n == wrote[best] && m < best {
			best = m
		}
	}
	return best
}

func claudeError(res claudeResult) error {
	msg := strings.TrimSpace(res.Result)
	if msg == "" {
		msg = res.Subtype
	}
	e := fmt.Errorf("claude: %s", msg)
	l := strings.ToLower(msg)
	// Auth / limit problems will not fix themselves within the retry window.
	// Texts: https://code.claude.com/docs/en/errors ("not your usage limit" is a
	// short throttle).
	for _, k := range []string{"login", "limit reached", "hit your", "credit balance", "selected model", "has been disabled", "has disabled"} {
		if strings.Contains(l, k) {
			return Permanent(e)
		}
	}
	return e
}

// parseClaudeOutput accepts the single-object form and the array form
// (verbose output) and returns the final "result" record.
func parseClaudeOutput(b []byte) (claudeResult, error) {
	b = bytes.TrimSpace(b)
	var res claudeResult
	if len(b) == 0 {
		return res, i18n.NewError("llm.err.empty")
	}
	if b[0] == '[' {
		var arr []claudeResult
		if err := json.Unmarshal(b, &arr); err != nil {
			return res, fmt.Errorf("bad JSON output: %w", err)
		}
		for i := len(arr) - 1; i >= 0; i-- {
			if arr[i].Type == "result" {
				return arr[i], nil
			}
		}
		return res, errors.New("no result record in output")
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return res, fmt.Errorf("bad JSON output: %w", err)
	}
	return res, nil
}

// --- Mistral Vibe ---

func (c *CLI) runVibe(ctx context.Context, r Request, dir string) (Response, error) {
	pf := filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(pf, []byte(r.User), 0o600); err != nil {
		return Response{}, err
	}
	args := []string{"--workdir", dir, "--prompt-file", pf, "--output", "json", "--max-turns", "1",
		"--enabled-tools", "ask_user_question"}
	if r.System != "" {
		sf := filepath.Join(dir, "system.txt")
		if err := os.WriteFile(sf, []byte(r.System), 0o600); err != nil {
			return Response{}, err
		}
		args = append(args, "--system-prompt-file", sf)
	}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	so, se, err := c.run(ctx, dir, "", args...)
	if err != nil && !json.Valid(so) {
		return Response{}, fmt.Errorf("vibe: %w: %s", err, tail(append(append(so, '\n'), se...), 300))
	}
	text, u, perr := parseVibeOutput(so)
	if perr != nil {
		return Response{}, fmt.Errorf("vibe: %w", perr)
	}
	return Response{Text: text, Usage: u}, nil
}

// parseVibeOutput reads `vibe --output json`. The exact schema is not
// documented, so this accepts an object with a text-like field, or an array
// of chat messages (last assistant message wins), or plain text.
func parseVibeOutput(b []byte) (string, Usage, error) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return "", Usage{}, i18n.NewError("llm.err.empty")
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return string(b), Usage{}, nil // not JSON: treat as plain text
	}
	return textFromAny(v), usageFromAny(v), nil
}

func textFromAny(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []any:
		for i := len(x) - 1; i >= 0; i-- {
			if m, ok := x[i].(map[string]any); ok {
				role, _ := m["role"].(string)
				if role == "" || role == "assistant" {
					if t := textFromAny(m); t != "" {
						return t
					}
				}
			}
		}
	case map[string]any:
		for _, k := range []string{"result", "response", "text", "content", "output", "message"} {
			if f, ok := x[k]; ok {
				if t := textFromAny(f); t != "" {
					return t
				}
			}
		}
		if p, ok := x["part"].(map[string]any); ok {
			return textFromAny(p)
		}
	}
	return ""
}

func usageFromAny(v any) Usage {
	m, ok := v.(map[string]any)
	if !ok {
		return Usage{}
	}
	u, _ := m["usage"].(map[string]any)
	if u == nil {
		u, _ = m["token_usage"].(map[string]any)
	}
	num := func(keys ...string) int {
		for _, k := range keys {
			if f, ok := u[k].(float64); ok {
				return int(f)
			}
		}
		return 0
	}
	return Usage{In: num("input_tokens", "prompt_tokens"), Out: num("output_tokens", "completion_tokens")}
}

// --- OpenCode ---

// The rules of an agent win over the general ones in OpenCode's config, so the
// adapter brings its own agent, without tools.
const (
	openCodeAgent  = "vardiya"
	openCodeConfig = `OPENCODE_CONFIG_CONTENT={"permission":{"*":"deny"},"agent":{"` + openCodeAgent + `":{"mode":"primary","permission":{"*":"deny"}}}}`
)

func (c *CLI) runOpenCode(ctx context.Context, r Request, dir string) (Response, error) {
	prompt := r.User
	if r.System != "" {
		prompt = r.System + "\n\n" + r.User
	}
	args := []string{"run", "--format", "json", "--dir", dir, "--agent", openCodeAgent}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	// stdin, like the other CLIs: long prompts exceed the command line limit.
	so, se, err := c.run(ctx, dir, prompt, args...)
	if err != nil && len(bytes.TrimSpace(so)) == 0 {
		return Response{}, fmt.Errorf("opencode: %w: %s", err, tail(se, 300))
	}
	// `--format json` prints one JSON event per line; text parts carry the
	// answer. Event names are not documented, so any event whose type
	// mentions "text" contributes its text.
	var sb strings.Builder
	failed := ""
	for _, line := range bytes.Split(so, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev map[string]any
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		if t, _ := ev["type"].(string); strings.Contains(t, "text") {
			sb.WriteString(textFromAny(ev))
		} else if t == "error" {
			failed = tail(line, 300)
			if e, ok := ev["error"].(map[string]any); ok {
				if m := contract.FirstNonBlank(textFromAny(e["data"]), textFromAny(e)); m != "" {
					failed = m
				}
			}
		}
	}
	if sb.Len() == 0 && (failed != "" || err != nil) {
		return Response{}, fmt.Errorf("opencode: %s", contract.FirstNonBlank(failed, tail(se, 300), "failed"))
	}
	if sb.Len() == 0 {
		return Response{}, errors.New("opencode: no text events in output")
	}
	return Response{Text: sb.String()}, nil
}
