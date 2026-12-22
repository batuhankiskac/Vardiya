package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBughuntR20AnthropicRedirect(t *testing.T) {
	got := ""
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Get("X-Api-Key") }))
	defer evil.Close()
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(evil.URL, "127.0.0.1", "localhost", 1)+r.URL.Path, 307)
	}))
	defer gw.Close()
	_, err := NewAnthropic("a", gw.URL, "sk-secret").Complete(context.Background(), Request{Model: "m", User: "hi"})
	t.Log(err)
	if got != "" {
		t.Errorf("key sent to another host: %q", got)
	}
}
func TestBughuntR20OpenCodePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake program is a shell script")
	}
	d := t.TempDir()
	bin := filepath.Join(d, "opencode")
	out := filepath.Join(d, "seen")
	os.WriteFile(bin, []byte("#!/bin/sh\ncat >/dev/null\n{ echo \"$@\"; env; ls -a; cat opencode.json; } > "+out+" 2>&1\necho '{\"type\":\"text\",\"part\":{\"text\":\"ok\"}}'\n"), 0o755)
	c, err := NewCLI("o", KindCLIOpenCode, bin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Complete(context.Background(), Request{User: "x"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if !strings.Contains(string(b), "\"deny\"") || !strings.Contains(string(b), "--agent vardiya") {
		t.Error("opencode started with its default permissions (tools allowed)")
	}
}

func TestBughuntR20GrokTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake program is a shell script")
	}
	d := t.TempDir()
	bin, out := filepath.Join(d, "grok"), filepath.Join(d, "seen")
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\" > "+out+"\necho '{\"text\":\"ok\"}'\n"), 0o755)
	c, err := NewCLI("g", KindCLIGrok, bin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Complete(context.Background(), Request{User: "x"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); !strings.Contains(string(b), "--tools todo_write ") {
		t.Errorf("grok may read files: %s", b)
	}
}
