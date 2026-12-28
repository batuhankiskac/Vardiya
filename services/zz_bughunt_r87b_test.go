package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Ashby names a board as its company writes itself: jobs.ashbyhq.com/Flock%20Safety.
func TestBughuntR87BBoardName(t *testing.T) {
	for _, c := range []struct {
		board string
		ok    bool
	}{
		{"Flock Safety", true},
		{"Flock%20Safety", true},
		{"trendyol", true}, // controls
		{"acme.ai", true},
		{"", false},
		{"../x", false},
		{"a/b", false},
		{"a?b=c", false},
	} {
		co, err := userCompany("", model.ATSAshby, c.board, "")
		if (err == nil) != c.ok {
			t.Errorf("%q: accepted %v, want %v (%v)", c.board, err == nil, c.ok, err)
		}
		if c.board == "Flock%20Safety" && err == nil && co.Board != "Flock Safety" {
			t.Errorf("stored as %q, which would be escaped twice", co.Board)
		}
	}
}
