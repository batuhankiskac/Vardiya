package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

func TestR81AATSCheckMixedScripts(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip(err)
	}
	for _, c := range []struct {
		name, person string
		skills       []string
		company      []string
	}{
		{"control: Arabic name", "ليلى حسن", nil, []string{"Clinic"}},
		{"control: Latin", "Leyla Hasan", []string{"Excel"}, []string{"Clinic", "Ward"}},
		{"name in both scripts", "Leyla Hasan ليلى حسن", nil, []string{"Clinic"}},
		{"name in both scripts, brackets", "ليلى حسن (Leyla Hasan)", nil, []string{"Clinic"}},
		{"name with dash", "דנה כהן-לוי", nil, []string{"Clinic"}},
		{"name with vowel signs", "مُحَمَّد علي", nil, []string{"Clinic"}},
		{"Lam-alef", "علاء الإبراهيم", nil, []string{"Clinic"}},
		{"Arabic companies", "Leyla Hasan", nil, []string{"مستشفى النور", "عيادة السلام"}},
		{"company in both scripts", "Leyla Hasan", nil, []string{"Clinic", "Al Noor مستشفى النور"}},
		{"company with digits", "Leyla Hasan", nil, []string{"Clinic", "مستشفى 57357"}},
		{"same company twice", "Leyla Hasan", nil, []string{"مستشفى النور", "Ward", "مستشفى النور"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := &profile.Profile{}
			p.Basics = profile.Basics{Name: c.person, Email: "ada@example.org", City: "Berlin", Summary: "Nurse with ten years on intensive care wards, responsible for training new colleagues, planning shifts and keeping the ward running at night and at weekends."}
			for i, co := range c.company {
				p.Experience = append(p.Experience, profile.Experience{Company: co, Role: "Nurse", Start: []string{"2020-01", "2018-01", "2015-01"}[i]})
			}
			profile.Normalize(p)
			var ids []string
			for _, e := range p.Experience {
				ids = append(ids, e.ID)
			}
			cv := BuildCV(p, Application{Lang: "en", Template: "classic", Selection: Selection{FactIDs: ids}})
			res, err := bin.Render(context.Background(), cv, pdftext.Pages)
			if err != nil {
				t.Fatal(err)
			}
			r, err := CheckPDF(context.Background(), res.PDF, cv, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range r.Checks {
				if !k.OK {
					t.Errorf("%s: %s", k.Name, k.Detail)
				}
			}
			if t.Failed() {
				x, _, _ := pdftext.Extract(context.Background(), res.PDF)
				t.Logf("%.300q", x)
			}
		})
	}
}
