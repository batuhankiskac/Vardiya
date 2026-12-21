package sources

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR9AInternsWelcomeLost(t *testing.T) {
	for i, s := range []string{
		"No experience needed - interns and new grads encouraged.",
		"You don't need a degree: interns are paid well.",
		"We do not require a degree for interns.",
		"We cannot sponsor visas - internships in Berlin are open.",
	} {
		j, ok := ParseHNComment(hnItem{ID: int64(i + 1), Text: "Acme | Multiple roles | Berlin | Onsite<p>We build rockets. " + s})
		if !ok || j.EmploymentHint != model.EmploymentInternship {
			t.Errorf("internship mark lost: %s", s)
		}
	}
}
