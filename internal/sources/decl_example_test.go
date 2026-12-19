package sources

import (
	"os"
	"path/filepath"
	"testing"
)

// Every example shipped under docs/examples/sources must stay valid.
func TestDocExamplesValid(t *testing.T) {
	files, _ := filepath.Glob("../../docs/examples/sources/*.yaml")
	if len(files) == 0 {
		t.Fatal("no examples found")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseDef(b); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
