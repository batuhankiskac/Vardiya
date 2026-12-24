package llm

import (
	"context"
	"os"
	"strings"
	"testing"
)

// The model name comes from the database, which may be an imported backup; it is
// an argument of the .cmd files npm installs on Windows, read by cmd.exe.
func TestBughuntR37CModelNameOfBatchFile(t *testing.T) {
	run := func(name string, k Kind, model string) (string, error) {
		path, argsFile := fakeCLIEnv(t, name, `{"type":"result","result":"ok","response":"ok"}`, 0, "")
		_, err := (&CLI{PID: "x", K: k, Path: path}).Complete(context.Background(), Request{User: "u", Model: model})
		args, _ := os.ReadFile(argsFile)
		return string(args), err
	}
	for _, k := range []Kind{KindCLIClaude, KindCLICodex, KindCLIAgy, KindCLIGemini, KindCLICopilot, KindCLIQwen, KindCLIGrok, KindCLIVibe, KindCLIOpenCode} {
		for _, m := range []string{"a&b", "a|b", "a>b", "a<b", "a^b", "%PATH%", "!x!", `a"b`, "a\nb", "a\rb"} {
			if args, err := run("cli.cmd", k, m); err == nil || !IsPermanent(err) || args != "" {
				t.Errorf("%s: model %q was passed on (err %v): %q", k, m, err, args)
			}
		}
	}
	for _, m := range []string{"", "sonnet", "claude-sonnet-5[1m]", "anthropic/claude-x:beta", "Gemini 3 Pro (High)", "us.model-v1:0", "model_1@20260101"} {
		if args, err := run("cli.cmd", KindCLIClaude, m); err != nil || !strings.Contains(args, m) {
			t.Errorf("model %q: %v\n%s", m, err, args)
		}
	}
	if args, err := run("claude", KindCLIClaude, "a&b"); err != nil || !strings.Contains(args, "a&b") {
		t.Errorf("a normal program gets its arguments as they are: %v\n%s", err, args)
	}
}
