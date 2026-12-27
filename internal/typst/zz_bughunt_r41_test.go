package typst

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A typst on PATH that does not run hides the copy Install put in the data dir.
func TestBughuntR41BrokenPathHidesManaged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	bad, data := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(bad, "typst"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	dest := ManagedPath(data)
	os.MkdirAll(filepath.Dir(dest), 0o755)
	os.WriteFile(dest, []byte("#!/bin/sh\necho typst 0.15.1\n"), 0o755)
	t.Setenv("PATH", bad)
	b, err := FindIn("", data)
	if err != nil || b.Path != dest {
		t.Fatalf("got %q, %v; want the installed copy", b.Path, err)
	}
}
