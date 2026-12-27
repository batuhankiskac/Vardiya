package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/batuhankiskac/vardiya/internal/contract"
	"os"
	"path/filepath"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// Adapters for the subscription CLIs added in Dec 2026. Each one runs the
// user's own installed binary in the empty temp dir prepared by Complete,
// in its non-interactive mode, without auto-approving any tool (job posts
// are untrusted text, so prompt injection must not be able to run commands).
// Flags were taken from the official docs / `--help` of each CLI; the codex
// and agy invocations were also smoke-tested live.

// joinPrompt merges system and user text for CLIs without a system flag.
func joinPrompt(r Request) string {
	if r.System == "" {
		return r.User
	}
	return r.System + "\n\n" + r.User
}

// stdinTrailer is passed with -p to CLIs that append the -p text to the
// piped stdin (gemini, qwen): the real prompt travels on stdin so its size is
// not limited by the OS command line (32 KB on Windows).
const stdinTrailer = "Follow the instructions above and reply."

// authOrQuota marks errors that will not go away on a retry.
func authOrQuota(e error, msg string) error {
	l := strings.ToLower(msg)
	for _, k := range []string{"not logged in", "login", "log in", "sign in", "unauthorized", "401", "403",
		"usage limit", "limit reached", "quota", "subscription"} {
		if strings.Contains(l, k) {
			return Permanent(e)
		}
	}
	return e
}

// --- OpenAI Codex CLI (`codex exec`) ---

// errCodexSchema means the model endpoint rejected --output-schema (OpenAI
// strict mode needs additionalProperties:false and every key required).
var errCodexSchema = errors.New("codex: schema rejected")

func (c *CLI) runCodex(ctx context.Context, r Request, dir string) (Response, error) {
	resp, err := c.codexOnce(ctx, r, dir, true)
	if errors.Is(err, errCodexSchema) {
		// Fall back once to prompt instructions; the Manager validates.
		r2 := r
		r2.User = r.User + "\n\n" + SchemaInstruction(r.Schema)
		return c.codexOnce(ctx, r2, dir, false)
	}
	return resp, err
}

// codexNoTools switches off what `codex exec` offers the model by default. The
// read-only sandbox only stops writes. A name the installed version does not
// know is an error, so list only names it has (checked with 0.140 to 0.179).
var codexNoTools = []string{
	"-c", "features.shell_tool=false", "-c", "features.unified_exec=false", "-c", "features.view_image=false",
	"-c", "features.multi_agent=false", "-c", "features.apps=false", "-c", "features.plugins=false",
	"-c", "web_search=disabled",
}

func (c *CLI) codexOnce(ctx context.Context, r Request, dir string, withSchema bool) (Response, error) {
	// --ignore-user-config keeps the user's MCP servers, hooks and profile out
	// (auth still comes from CODEX_HOME); read-only sandbox + empty cwd; the
	// session is not persisted; "-" reads the prompt from stdin.
	args := []string{"exec", "--skip-git-repo-check", "--ephemeral", "--ignore-user-config", "--ignore-rules",
		"--sandbox", "read-only", "--cd", dir, "--json", "--color", "never"}
	args = append(args, codexNoTools...)
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	if withSchema && len(r.Schema) > 0 {
		sf := filepath.Join(dir, "schema.json")
		if err := os.WriteFile(sf, r.Schema, 0o600); err != nil {
			return Response{}, err
		}
		args = append(args, "--output-schema", sf)
	}
	args = append(args, "-")
	so, se, err := c.run(ctx, dir, joinPrompt(r), args...)
	text, u, perr := parseCodexOutput(so)
	if perr != nil {
		if errors.Is(perr, errCodexSchema) {
			return Response{}, perr
		}
		if len(bytes.TrimSpace(so)) == 0 && err != nil {
			return Response{}, authOrQuota(fmt.Errorf("codex: %w: %s", err, tail(se, 300)), string(se))
		}
		return Response{}, authOrQuota(fmt.Errorf("codex: %w", perr), perr.Error())
	}
	return Response{Text: text, Usage: u}, nil
}

// parseCodexOutput reads `codex exec --json` JSONL events: the last
// item.completed agent_message is the answer, turn.completed carries usage,
// error / turn.failed carry failures.
func parseCodexOutput(b []byte) (string, Usage, error) {
	var text, errMsg string
	var u Usage
	for _, line := range bytes.Split(b, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev struct {
			Type string `json:"type"`
			Item struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
			Usage struct {
				Input  int `json:"input_tokens"`
				Cached int `json:"cached_input_tokens"`
				Output int `json:"output_tokens"`
			} `json:"usage"`
			Message string `json:"message"`
			Error   struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		switch ev.Type {
		case "item.completed":
			if ev.Item.Type == "agent_message" {
				text = ev.Item.Text
			}
		case "turn.completed":
			u = Usage{In: max(ev.Usage.Input-ev.Usage.Cached, 0), Out: ev.Usage.Output, CachedIn: ev.Usage.Cached}
		case "error":
			errMsg = ev.Message
		case "turn.failed":
			errMsg = contract.FirstNonBlank(ev.Error.Message, errMsg)
		}
	}
	if errMsg != "" && text == "" {
		if strings.Contains(errMsg, "invalid_json_schema") || strings.Contains(errMsg, "Invalid schema") {
			return "", u, errCodexSchema
		}
		return "", u, errors.New(contract.Clip(errMsg, 400))
	}
	if text == "" {
		return "", u, errors.New("no agent_message in output")
	}
	return text, u, nil
}

// --- Google Antigravity CLI (`agy`) ---

// agySettings denies every tool that has a permission name, for this run only:
// --sandbox alone lets the model read any file of the user. A deny rule wins
// over the allow rules of the user's own settings (checked with 1.5.32). Web
// search has no permission name and stays on.
const agySettings = `{"allowNonWorkspaceAccess":false,"permissions":{"deny":["read_file(*)","write_file(*)","command(*)","unsandboxed(*)","read_url(*)","execute_url(*)","mcp(*)"]}}`

func (c *CLI) runAgy(ctx context.Context, r Request, dir string) (Response, error) {
	// The prompt goes in as one stream-json "user" event on stdin (verified
	// with agy 1.5.32): text-mode print only takes the prompt from argv.
	// No --dangerously-skip-permissions and never --mode auto; --sandbox adds
	// terminal restrictions; slash commands/skills are off.
	msg, _ := json.Marshal(map[string]any{"event": "user", "message": map[string]string{"role": "user", "content": joinPrompt(r)}})
	args := []string{"--input-format", "stream-json", "--output-format", "stream-json",
		"--disable-slash-commands", "--sandbox", "--settings", agySettings, "--print-timeout", fmt.Sprintf("%ds", int(r.Timeout.Seconds()))}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	if len(r.Schema) > 0 && c.NativeSchema() {
		args = append(args, "--json-schema", string(r.Schema))
	}
	args = append(args, "--print=")
	so, se, err := c.run(ctx, dir, string(msg)+"\n", args...)
	res, perr := parseAgyOutput(so)
	if perr != nil {
		if err != nil {
			return Response{}, authOrQuota(fmt.Errorf("agy: %w: %s", err, tail(se, 300)), string(se))
		}
		return Response{}, fmt.Errorf("agy: %w", perr)
	}
	if !strings.EqualFold(res.Status, "SUCCESS") {
		msg := contract.FirstNonBlank(res.Error, res.Status)
		return Response{}, authOrQuota(fmt.Errorf("agy: %s", msg), msg)
	}
	text := res.Response
	if len(res.StructuredOutput) > 0 && string(res.StructuredOutput) != "null" {
		text = string(res.StructuredOutput)
	}
	return Response{Text: text, Usage: Usage{
		In: max(res.Usage.Input-res.Usage.CacheRead, 0), Out: res.Usage.Output, CachedIn: res.Usage.CacheRead,
	}}, nil
}

type agyResult struct {
	Status           string          `json:"status"`
	Response         string          `json:"response"`
	Error            string          `json:"error"`
	StructuredOutput json.RawMessage `json:"structured_output"`
	Usage            struct {
		Input     int `json:"input_tokens"`
		Output    int `json:"output_tokens"`
		CacheRead int `json:"cache_read_tokens"`
	} `json:"usage"`
}

// parseAgyOutput accepts the stream-json form (last {"event":"result"} line)
// and the single-object --output-format json form.
func parseAgyOutput(b []byte) (agyResult, error) {
	var res agyResult
	found := false
	for _, line := range bytes.Split(b, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev struct {
			Event  string          `json:"event"`
			Result json.RawMessage `json:"result"`
			Status string          `json:"status"`
		}
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		switch {
		case ev.Event == "result" && len(ev.Result) > 0:
			if json.Unmarshal(ev.Result, &res) == nil {
				found = true
			}
		case ev.Event == "" && ev.Status != "":
			if json.Unmarshal(line, &res) == nil {
				found = true
			}
		}
	}
	if !found {
		return res, errors.New("no result in output")
	}
	return res, nil
}

// --- Google Gemini CLI (`gemini -p`) ---

// geminiTrust lets the CLI work in the empty temp dir: unattended it refuses a
// folder it does not trust, and drops the plan mode there.
const geminiTrust = "GEMINI_CLI_TRUST_WORKSPACE=true"

// geminiPolicy denies every tool; denied tools are not offered to the model.
const geminiPolicy = "[[rule]]\ntoolName = \"*\"\ndecision = \"deny\"\npriority = 999\n"

func (c *CLI) runGemini(ctx context.Context, r Request, dir string) (Response, error) {
	// --approval-mode plan is the read-only mode; the prompt is piped on stdin
	// and the -p text is appended to it by the CLI. No extensions or MCP
	// servers of the user ("none" matches no name). run adds geminiTrust.
	pf := filepath.Join(dir, "policy.toml")
	if err := os.WriteFile(pf, []byte(geminiPolicy), 0o600); err != nil {
		return Response{}, err
	}
	args := []string{"-p", stdinTrailer, "--output-format", "json", "--approval-mode", "plan",
		"--policy", pf, "--allowed-mcp-server-names", "none", "--extensions", "none"}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	so, se, err := c.run(ctx, dir, joinPrompt(r), args...)
	var res struct {
		Response string `json:"response"`
		Error    *struct {
			Message string `json:"message"`
		} `json:"error"`
		Stats struct {
			Models map[string]struct {
				Tokens struct {
					Prompt     int `json:"prompt"`
					Candidates int `json:"candidates"`
					Cached     int `json:"cached"`
				} `json:"tokens"`
			} `json:"models"`
		} `json:"stats"`
	}
	if perr := json.Unmarshal(lastJSONObject(so), &res); perr != nil {
		if err != nil {
			return Response{}, authOrQuota(fmt.Errorf("gemini: %w: %s", err, tail(se, 300)), string(se))
		}
		return Response{}, fmt.Errorf("gemini: bad JSON output: %w", perr)
	}
	if res.Error != nil && res.Error.Message != "" {
		return Response{}, authOrQuota(fmt.Errorf("gemini: %s", res.Error.Message), res.Error.Message)
	}
	out := Response{Text: res.Response}
	wrote := map[string]int{}
	for m, st := range res.Stats.Models {
		wrote[m] = st.Tokens.Candidates
		out.Usage.In += max(st.Tokens.Prompt-st.Tokens.Cached, 0)
		out.Usage.CachedIn += st.Tokens.Cached
		out.Usage.Out += st.Tokens.Candidates
	}
	out.Model = mainModel(wrote)
	if strings.TrimSpace(out.Text) == "" {
		return out, errors.New("gemini: empty response")
	}
	return out, nil
}

// lastJSONObject returns the last line-level JSON object of b, or b itself
// (CLIs sometimes print warnings before the JSON document).
func lastJSONObject(b []byte) []byte {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '{' && json.Valid(b) {
		return b
	}
	if i := bytes.Index(b, []byte("\n{")); i >= 0 {
		if cand := bytes.TrimSpace(b[i+1:]); json.Valid(cand) {
			return cand
		}
	}
	return b
}

// --- GitHub Copilot CLI (`copilot`) ---

func (c *CLI) runCopilot(ctx context.Context, r Request, dir string) (Response, error) {
	// Piped stdin is the prompt (no -p, which would make the CLI ignore
	// stdin); -s prints only the answer; --no-ask-user stops clarifying
	// questions. "none" matches no tool, so the model is offered none; some
	// tools need no approval. No --allow-tool / --allow-all-tools. GH_TOKEN / COPILOT_GITHUB_TOKEN
	// are not stripped: they authenticate the same Copilot subscription.
	args := []string{"-s", "--no-ask-user", "--available-tools", "none", "--disable-builtin-mcps"}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	so, se, err := c.run(ctx, dir, joinPrompt(r), args...)
	text := strings.TrimSpace(string(so))
	if err != nil || text == "" {
		msg := contract.FirstNonBlank(tail(se, 300), text)
		if err == nil {
			err = i18n.NewError("llm.err.empty")
		}
		return Response{}, authOrQuota(fmt.Errorf("copilot: %w: %s", err, msg), msg)
	}
	return Response{Text: text}, nil
}

// --- Qwen Code (`qwen -p`) ---

func (c *CLI) runQwen(ctx context.Context, r Request, dir string) (Response, error) {
	// --approval-mode plan = read-only. JSON output is an array of messages
	// whose last "result" record mirrors Claude Code's, so the Claude parser
	// is reused. "none" matches no tool, server or extension name.
	args := []string{"-p", stdinTrailer, "--output-format", "json", "--approval-mode", "plan",
		"--core-tools", "none", "--allowed-mcp-server-names", "none", "--extensions", "none"}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	so, se, err := c.run(ctx, dir, joinPrompt(r), args...)
	res, perr := parseClaudeOutput(so)
	if perr != nil {
		if err != nil {
			return Response{}, authOrQuota(fmt.Errorf("qwen: %w: %s", err, tail(se, 300)), string(se))
		}
		return Response{}, fmt.Errorf("qwen: %w", perr)
	}
	if res.IsError {
		msg := contract.FirstNonBlank(strings.TrimSpace(res.Result), res.Subtype, "error")
		return Response{}, authOrQuota(fmt.Errorf("qwen: %s", msg), msg)
	}
	return Response{Text: res.Result, Usage: Usage{
		In: res.Usage.InputTokens, Out: res.Usage.OutputTokens, CachedIn: res.Usage.CacheReadInputTokens,
	}}, nil
}

// --- xAI Grok Build CLI (`grok`) ---

func (c *CLI) runGrok(ctx context.Context, r Request, dir string) (Response, error) {
	// Headless mode does not read stdin, so the prompt goes in a file.
	// No --always-approve/--yolo. --tools lists what is left; an empty list is
	// ignored, so the to-do list stays.
	pf := filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(pf, []byte(joinPrompt(r)), 0o600); err != nil {
		return Response{}, err
	}
	args := []string{"--no-auto-update", "--prompt-file", pf, "--output-format", "json", "--cwd", dir,
		"--tools", "todo_write", "--disallowed-tools", "run_terminal_cmd", "--no-subagents", "--disable-web-search"}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	so, se, err := c.run(ctx, dir, "", args...)
	var res struct {
		Type    string  `json:"type"`
		Message string  `json:"message"`
		Text    string  `json:"text"`
		Cost    float64 `json:"total_cost_usd"`
	}
	obj := lastJSONObject(so)
	if perr := json.Unmarshal(obj, &res); perr != nil {
		if err != nil {
			return Response{}, authOrQuota(fmt.Errorf("grok: %w: %s", err, tail(se, 300)), string(se))
		}
		return Response{}, fmt.Errorf("grok: bad JSON output: %w", perr)
	}
	if res.Type == "error" {
		return Response{}, authOrQuota(fmt.Errorf("grok: %s", res.Message), res.Message)
	}
	var generic any
	_ = json.Unmarshal(obj, &generic)
	out := Response{Text: res.Text, Usage: usageFromAny(generic), CostUSD: res.Cost}
	if strings.TrimSpace(out.Text) == "" {
		return out, errors.New("grok: empty response")
	}
	return out, nil
}
