package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR88AAshbyTwice(t *testing.T) {
	for _, second := range []string{"Flock%20Safety", "Flock Safety", "flock safety", "FLOCK%20safety", " Flock Safety "} {
		s := NewSourceService(openWatchStore(t), nil, nil)
		if _, err := s.AddCompany(t.Context(), "", model.ATSAshby, "Flock Safety", ""); err != nil {
			t.Fatal(err)
		}
		if slug, err := s.AddCompany(t.Context(), "", model.ATSAshby, second, ""); err == nil {
			t.Errorf("%q added again as %s", second, slug)
		}
		if slug, err := s.AddCompany(t.Context(), "", model.ATSAshby, "flock-safety", ""); err != nil || slug != "u-flock-safety-2" {
			t.Errorf("other board: %q %v", slug, err)
		}
		if err := s.RemoveCompany(t.Context(), "u-flock-safety"); err != nil {
			t.Error(err)
		}
		if slug, err := s.AddCompany(t.Context(), "", model.ATSAshby, second, ""); err != nil || slug != "u-flock-safety" {
			t.Errorf("again: %q %v", slug, err)
		}
	}
	for _, b := range []string{"Flock%20Safety%20", "%20Flock%20Safety", "Flock%2FSafety", "Flock%3Fa", "Flock%2520Safety", "Flock+Safety", "Flock%", "a%20..", "%2e%2e", "Flock  Safety", "Flock%20Safety/", "Café", "Ben & Jerry"} {
		co, err := userCompany("", model.ATSAshby, b, "")
		t.Logf("%q -> %q %v", b, co.Board, err)
	}
}
