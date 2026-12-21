package collect

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A board without postings must not send null to the interface.
func TestBughuntR7ProbeEmptyBoard(t *testing.T) {
	c := &Collector{sources: sources.Registry{model.ATSLever: &fakeSource{}}}
	r, err := c.Probe(context.Background(), model.Company{Name: "Acme", ATS: model.ATSLever, Board: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(r); strings.Contains(string(b), "null") {
		t.Errorf("probe of an empty board: %s", b)
	}
}
