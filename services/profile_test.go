package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A profile.yaml that does not parse must still come back from Get (with the
// raw text and the error) so the Profile screen can open the YAML tab.
func TestGetBrokenProfileReturnsRawYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), profile.FileName)
	broken := "schema_version: 1\nbasics:\n  name: Ayşe\n  nonsense_key: 1\n"
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewProfileService(profile.File{Path: path}, nil, nil)
	doc, err := s.Get(context.Background())
	if err != nil {
		t.Fatalf("Get must not fail on a parse error: %v", err)
	}
	if doc.LoadError == "" || !strings.Contains(doc.LoadError, "nonsense_key") || doc.YAML != broken || doc.Profile != nil || !doc.Exists {
		t.Fatalf("doc = %+v", doc)
	}
	// The healthy path is unchanged.
	if err := os.WriteFile(path, []byte("schema_version: 1\nbasics:\n  name: Ayşe\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err = s.Get(context.Background())
	if err != nil || doc.LoadError != "" || doc.Profile == nil {
		t.Fatalf("healthy doc = %+v err=%v", doc, err)
	}
}
