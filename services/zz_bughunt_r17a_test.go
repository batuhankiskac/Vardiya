package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// Regression of SV-21: a board typed in another letter case was refused by its
// slug; now it is added as a second company with a second copy of every job.
func TestBughuntR17ASameBoardOtherCase(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/v.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := NewSourceService(st, nil, nil)
	if _, err := s.AddCompany(t.Context(), "Acme", "greenhouse", "acme", ""); err != nil {
		t.Fatal(err)
	}
	if slug, err := s.AddCompany(t.Context(), "Acme", "greenhouse", "Acme", ""); err == nil {
		t.Errorf("added again as %s", slug)
	}
}
