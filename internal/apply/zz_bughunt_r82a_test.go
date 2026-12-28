package apply

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

func TestR82AFindIn(t *testing.T) {
	for _, c := range []struct {
		name, page, want string
		found            bool
	}{
		{"control: Arabic", "ليلى حسن Berlin", "ليلى حسن", true},
		{"control: letters turned", "نسح ىليل Berlin", "ليلى حسن", true},
		{"control: another name", "عمر حسن Berlin", "ليلى حسن", false},
		{"a mark on its own", "عمر حسن Berlin", "َ ليلى حسن", false},
		{"brackets", "Berlin (ליאת) כהן", "כהן (ליאת)", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ch := make(chan bool, 1)
			go func() { i, _ := findIn(squash(c.page), c.want); ch <- i >= 0 }()
			select {
			case got := <-ch:
				if got != c.found {
					t.Errorf("found %v", got)
				}
			case <-time.After(3 * time.Second):
				t.Error("never ends")
			}
		})
	}
}

func TestR82AReadabilityRoles(t *testing.T) {
	bin, err := typst.Find("")
	if err != nil {
		t.Skip(err)
	}
	for _, c := range []struct {
		name  string
		roles []string
	}{
		{"control: Latin", []string{"Head nurse", "Nurse"}},
		{"Arabic", []string{"رئيسة التمريض", "ممرضة"}},
		{"one inside the other", []string{"ممرضة", "ممرضة أولى"}},
		{"one inside the other 2", []string{"ممرضة أولى", "ممرضة"}},
		{"emoji first", []string{"❤️ رئيسة التمريض", "ممرضة"}},
		{"Persian, joiner", []string{"برنامه‌نویس ارشد", "برنامه‌نویس"}},
		{"Urdu", []string{"سینئر نرس", "نرس"}},
		{"Hebrew quotes", []string{"מנכ״ל", "סמנכ״ל כספים", "רו\"ח"}},
		{"Arabic digits", []string{"معلم الصف ٥", "معلم الصف 12"}},
		{"and Latin", []string{"مطور C++ / Python", "مطور .NET"}},
		{"long", []string{"مديرة قسم التمريض في وحدة العناية المركزة لحديثي الولادة والأطفال في المستشفى الجامعي الكبير في المدينة القديمة", "ممرضة"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := &profile.Profile{}
			p.Basics = profile.Basics{Name: "Leyla Hasan", Email: "ada@example.org", City: "Berlin", Summary: "Nurse with ten years on intensive care wards, responsible for training new colleagues, planning shifts and keeping the ward records in order."}
			var ids []string
			for i, r := range c.roles {
				p.Experience = append(p.Experience, profile.Experience{Company: []string{"Clinic", "Ward", "Lab"}[i], Role: r, Start: []string{"2020-01", "2018-01", "2015-01"}[i]})
			}
			profile.Normalize(p)
			for _, e := range p.Experience {
				ids = append(ids, e.ID)
			}
			cv := BuildCV(p, Application{Lang: "en", Template: "classic", Selection: Selection{FactIDs: ids}})
			res, err := bin.Render(context.Background(), cv, pdftext.Pages)
			if err != nil {
				t.Fatal(err)
			}
			type answer struct {
				r   ATSReport
				err error
			}
			ch := make(chan answer, 1)
			go func() { r, err := CheckPDF(context.Background(), res.PDF, cv, nil); ch <- answer{r, err} }()
			var r ATSReport
			select {
			case a := <-ch:
				if r = a.r; a.err != nil {
					t.Fatal(a.err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the check never ends")
			}
			for _, k := range r.Checks {
				if !k.OK {
					t.Errorf("%s: %s", k.Name, k.Detail)
				}
			}
			if t.Failed() {
				x, _, _ := pdftext.Extract(context.Background(), res.PDF)
				t.Logf("%.400q", x)
			}
		})
	}
}
