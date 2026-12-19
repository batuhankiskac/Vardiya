package pipeline

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/roles"
)

// The schema is assembled from roles.All at init; it must stay valid JSON and
// must not offer the legacy "business" category.
func TestExtractionSchemaEnums(t *testing.T) {
	var s struct {
		Properties map[string]struct {
			Enum []string `json:"enum"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(extractionSchema, &s); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
	re := s.Properties["role_category"].Enum
	if !slices.Equal(re, roles.All) || slices.Contains(re, roles.Business) {
		t.Fatalf("role enum = %v", re)
	}
	se := s.Properties["seniority"].Enum
	for _, want := range []string{"manager", "director", "unknown"} {
		if !slices.Contains(se, want) {
			t.Fatalf("seniority enum %v misses %q", se, want)
		}
	}
	if !validSeniority("director") || validSeniority("staff") {
		t.Fatal("validSeniority misbehaves")
	}
}
