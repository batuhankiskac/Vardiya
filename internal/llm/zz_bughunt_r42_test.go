//go:build !windows

package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func r42Script(t *testing.T, body string) (*CLI, string) {
	dir := t.TempDir()
	sh := filepath.Join(dir, "copilot")
	if err := os.WriteFile(sh, []byte("#!/bin/sh\n"+strings.ReplaceAll(body, "PIDFILE", filepath.Join(dir, "pid"))), 0o755); err != nil {
		t.Fatal(err)
	}
	return &CLI{PID: "x", K: KindCLICopilot, Path: sh}, filepath.Join(dir, "pid")
}

func TestR42CancelTree(t *testing.T) {
	c, pidFile := r42Script(t, "sleep 30 &\necho $! > PIDFILE\nwait\n")
	if _, err := c.Complete(context.Background(), Request{User: "hi", Timeout: time.Second}); err == nil {
		t.Fatal("no error after the timeout")
	}
	b, _ := os.ReadFile(pidFile)
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if pid == 0 {
		t.Fatal("the script did not start")
	}
	for range 20 { // a killed orphan stays visible until init reaps it
		if st, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil && strings.Contains(string(st), ") Z ") || syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Errorf("child %d still runs after the timeout", pid)
}

func TestR42LeftoverChild(t *testing.T) {
	c, _ := r42Script(t, "cat >/dev/null\necho answer\nsleep 5 &\n")
	if r, err := c.Complete(context.Background(), Request{User: "hi", Timeout: 20 * time.Second}); err != nil || r.Text != "answer" {
		t.Errorf("text=%q err=%v", r.Text, err)
	}
}

func TestR42Embeddings(t *testing.T) {
	embed := func(body string) ([][]float32, error) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, body)
		}))
		defer s.Close()
		a, err := NewOpenAICompat("p", "", s.URL+"/v1", "", "")
		if err != nil {
			t.Fatal(err)
		}
		return a.Embed(context.Background(), "m", []string{"a", "b"})
	}
	if v, err := embed(`{"data":[{"index":0},{"index":1,"embedding":null}]}`); err == nil {
		t.Errorf("empty vectors accepted: %v", v)
	}
	if v, err := embed(`{"data":[{"index":1,"embedding":[0,1]},{"index":0,"embedding":[1,0]}]}`); err != nil || v[0][0] != 1 {
		t.Errorf("by index: %v %v", v, err)
	}
	if v, err := embed(`{"data":[{"index":0,"embedding":[1,0]},{"index":0,"embedding":[0,1]}]}`); err != nil || v[0][0] != 1 || v[1][1] != 1 {
		t.Errorf("without an index: %v %v", v, err)
	}
}
