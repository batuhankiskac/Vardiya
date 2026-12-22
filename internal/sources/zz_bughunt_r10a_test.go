package sources

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR10AHNNoInternsWording(t *testing.T) {
	for _, s := range []string{"We don't need interns.", "No recruiters - no interns please.", "No visa sponsorship - no interns."} {
		rj, ok := ParseHNComment(hnItem{ID: 1, Text: "Acme | Senior Backend Engineer | Berlin | ONSITE<p>" + s})
		if !ok || rj.EmploymentHint == model.EmploymentInternship {
			t.Errorf("ok=%v hint=%q for a senior job with %q", ok, rj.EmploymentHint, s)
		}
	}
}
