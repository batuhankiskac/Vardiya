package llm

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBughuntLM1(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	d := t.TempDir()
	bin, argv := filepath.Join(d, "opencode"), filepath.Join(d, "argv")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + argv + "'\necho '{\"type\":\"text\",\"text\":\"OK\"}'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	c := &CLI{PID: "p", K: KindCLIOpenCode, Path: bin}
	if _, err := c.Complete(context.Background(), Request{User: "job text marker"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(argv)
	if strings.Contains(string(b), "job text marker") {
		t.Errorf("prompt is passed on the command line:\n%s", b)
	}
	if _, err := c.Complete(context.Background(), Request{User: strings.Repeat("a", 200_000)}); err != nil {
		t.Errorf("long prompt fails: %v", err)
	}
}
