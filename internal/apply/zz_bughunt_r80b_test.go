package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// The ATS check reads the made PDF back. The page of a name in right-to-left script is
// right, but the check says that it cannot be read.
func TestR80BATSCheckReadsRightToLeft(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip(err)
	}
	fixed := func(name string) func(string) string { return func(string) string { return name } }
	for _, c := range []struct {
		name          string
		page, checked func(string) string
		ok            bool
	}{
		{"control: Latin", fixed("Leyla Hasan"), fixed("Leyla Hasan"), true},
		{"control: another Latin name on the page", fixed("Leyla Hasan"), fixed("Ada Demir"), false},
		{"control: another Arabic name on the page", fixed("ليلى حسن"), fixed("سمير خوري"), false},
		{"Arabic", fixed("ليلى حسن"), fixed("ليلى حسن"), true},
		{"Hebrew", fixed("דנה כהן"), fixed("דנה כהן"), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			cv := func(v func(string) string) typst.CV {
				p := &profile.Profile{}
				p.Basics = profile.Basics{Name: v(""), Email: "ada@example.org", City: "Berlin", Summary: "Nurse with ten years on intensive care wards, responsible for training new colleagues, planning shifts and keeping the ward running at night and at weekends."}
				p.Experience = []profile.Experience{{Company: "Clinic", Role: "Nurse", Start: "2015-01"}}
				profile.Normalize(p)
				return BuildCV(p, Application{Lang: "en", Template: "classic", Selection: Selection{FactIDs: []string{p.Experience[0].ID}}})
			}
			res, err := bin.Render(context.Background(), cv(c.page), pdftext.Pages)
			if err != nil {
				t.Fatal(err)
			}
			r, err := CheckPDF(context.Background(), res.PDF, cv(c.checked), nil)
			if err != nil {
				t.Fatal(err)
			}
			failed := ""
			for _, k := range r.Checks {
				if !k.OK {
					failed += k.Name + ": " + k.Detail + "; "
				}
			}
			if (failed == "") != c.ok {
				t.Errorf("all checks passed = %v, want %v: %s", failed == "", c.ok, failed)
			}
		})
	}
}
