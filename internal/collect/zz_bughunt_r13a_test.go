package collect

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

func TestBughuntR13AContractField(t *testing.T) {
	for _, s := range []string{"Contract / Procurement Specialist", "Contract/Commercial Manager"} {
		if got := ClassifyEmployment(s, model.EmploymentFullTime); got != model.EmploymentFullTime {
			t.Errorf("%q (board says full time) = %s", s, got)
		}
	}
}

// The last day of a posting is 31 December in Turkey in all of these forms.
func TestBughuntR13ADeadlineDay(t *testing.T) {
	tr := time.FixedZone("TR", 3*3600)
	for _, s := range []string{"2026-12-31", "2026-12-31T23:59", "2026-12-31 23:59:59", "2026-12-31T23:59:59", "2026-12-31T23:59:59Z", "2026-12-31T23:59:59+0300", "2026-12-31T00:00:00+03:00", "2026-12-31T00:00:00+0300", "2026-12-31T00:00"} {
		raw := webfetch.RawFromJobPosting(webfetch.JobPostingLD{Title: "Cook", ValidThrough: s}, "https://x.com/1", "text")
		j := Normalize(model.Company{Slug: "a", Name: "A", ATS: model.ATSYouthall}, raw)
		d := model.ParseTime(j.DeadlineAt).In(tr)
		if d.Day() != 31 || d.Hour() < 23 {
			t.Errorf("validThrough %q: deadline %s = %s in Turkey", s, j.DeadlineAt, d.Format("2 Jan 15:04"))
		}
	}
}
