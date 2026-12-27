// file: internal/typst/zz_bughunt_r51c_test.go
package typst

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// An app update that raises Version must not lose the typst that the previous
// version installed: PDFs would stop until the user downloads it again.
func TestR51InstalledTypstSurvivesVersionBump(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts")
	}
	for _, p := range candidates() {
		if _, err := os.Stat(p); err == nil {
			t.Skipf("a system typst is installed: %s", p)
		}
	}
	t.Setenv("PATH", t.TempDir())
	for _, c := range []struct{ name, dir string }{
		{"control: installed by this version", "typst-" + Version},
		{"installed by the version before", "typst-0.14.2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := t.TempDir()
			bin := filepath.Join(data, "tools", c.dir, exeName())
			if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(bin, []byte("#!/bin/sh\necho typst test\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			if b, err := FindIn("", data); err != nil || b.Path != bin {
				t.Errorf("FindIn = %q, %v; want %s", b.Path, err, bin)
			}
		})
	}
}
