package llm

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// startCLI runs a fake program for kind and returns its arguments (one per
// line) followed by its environment.
func startCLI(t *testing.T, kind Kind, output string, env ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake program is a shell script")
	}
	d := t.TempDir()
	bin, out := filepath.Join(d, "cli"), filepath.Join(d, "seen")
	script := "#!/bin/sh\ncat >/dev/null\n{ printf '%s\\n' \"$@\"; env; cat policy.toml 2>/dev/null; } > '" + out + "'\ncat <<'EOF'\n" + output + "\nEOF\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	c := &CLI{PID: "x", K: kind, Path: bin, Env: append([]string{"PATH=/usr/bin:/bin"}, env...)}
	if _, err := c.Complete(context.Background(), Request{User: "x"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return "\n" + string(b)
}

// SEC-13, SEC-14: job text goes to these programs, so they start without tools.
func TestBughuntR25CLIsWithoutTools(t *testing.T) {
	const result = `[{"type":"result","subtype":"success","result":"ok"}]`
	for _, c := range []struct {
		kind   Kind
		output string
		want   []string
	}{
		{KindCLICodex, codexOK, []string{"features.shell_tool=false", "features.unified_exec=false",
			"features.view_image=false", "features.apps=false", "features.plugins=false",
			"features.multi_agent=false", "web_search=disabled"}},
		{KindCLICopilot, "ok", []string{"--available-tools\nnone", "--disable-builtin-mcps"}},
		{KindCLIQwen, result, []string{"--core-tools\nnone", "--allowed-mcp-server-names\nnone", "--extensions\nnone"}},
		{KindCLIGemini, `{"response":"ok"}`, []string{"--policy", `decision = "deny"`, "--allowed-mcp-server-names\nnone", "--extensions\nnone"}},
	} {
		seen := startCLI(t, c.kind, c.output)
		for _, w := range c.want {
			if !strings.Contains(seen, "\n"+w+"\n") {
				t.Errorf("%s started without %q", c.kind, w)
			}
		}
	}
}

// SEC-14: a variable of the user's shell must not approve every tool.
func TestBughuntR25CopilotApprovalEnv(t *testing.T) {
	seen := startCLI(t, KindCLICopilot, "ok", "COPILOT_ALLOW_ALL=true", "COPILOT_ASSISTED_APPROVAL=true", "GH_TOKEN=t")
	if strings.Contains(seen, "COPILOT_ALLOW_ALL") || strings.Contains(seen, "COPILOT_ASSISTED_APPROVAL") {
		t.Error("an approval variable reached the program")
	}
	if !strings.Contains(seen, "\nGH_TOKEN=t\n") {
		t.Error("the login variable is gone")
	}
}

// LM-12: Gemini CLI refuses to run unattended in a folder it does not trust.
func TestBughuntR25GeminiTrustsWorkFolder(t *testing.T) {
	seen := startCLI(t, KindCLIGemini, `{"response":"ok"}`, "GEMINI_CLI_TRUST_WORKSPACE=false")
	if !strings.Contains(seen, "\nGEMINI_CLI_TRUST_WORKSPACE=true\n") || strings.Contains(seen, "TRUST_WORKSPACE=false") {
		t.Error("the work folder is not trusted")
	}
}
