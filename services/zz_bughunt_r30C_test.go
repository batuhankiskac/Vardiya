package services

import (
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A board that is already in the list of companies cannot be added a second
// time: each of its jobs would be shown twice.
func TestBughuntR30CAddListedCompany(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := t.Context()
	list := []model.Company{
		{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse, Board: "acmeinc"},
		{Slug: "globex", Name: "Globex (Türkiye)", ATS: model.ATSGreenhouse, Board: "globex", Countries: []string{"TR"}},
		{Slug: "gone", Name: "Gone", ATS: model.ATSGreenhouse, Board: "gone"},
	}
	if err := st.SyncCompanies(ctx, list); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncCompanies(ctx, list[:2]); err != nil { // "gone" left the list
		t.Fatal(err)
	}
	s := NewSourceService(st, nil, nil)
	if slug, err := s.AddCompany(ctx, "Acme", model.ATSGreenhouse, "AcmeInc", ""); err == nil {
		t.Errorf("the listed board was added again as %q", slug)
	}
	for _, tc := range []struct {
		ats   model.ATS
		board string
	}{{model.ATSGreenhouse, "globex"}, {model.ATSGreenhouse, "gone"}, {model.ATSLever, "acmeinc"}, {model.ATSGreenhouse, "other"}} {
		if _, err := s.AddCompany(ctx, "", tc.ats, tc.board, ""); err != nil {
			t.Errorf("%s/%s: %v", tc.ats, tc.board, err)
		}
	}
}
