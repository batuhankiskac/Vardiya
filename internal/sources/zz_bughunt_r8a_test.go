package sources

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR8ANoInterns(t *testing.T) {
	for i, s := range []string{
		"We are not able to hire interns.",
		"Sorry, we don't have internships at this time.",
		"We are not looking for juniors or interns.",
		"No juniors or interns please.",
		"We can't sponsor visas or hire interns.",
	} {
		j, ok := ParseHNComment(hnItem{ID: int64(i + 1), Text: "Acme | Senior Backend Engineer | Berlin | Onsite<p>We build rockets. " + s})
		if !ok || j.EmploymentHint == model.EmploymentInternship {
			t.Errorf("senior job marked as internship: %s", s)
		}
	}
}
