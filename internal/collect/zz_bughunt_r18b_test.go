package collect

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Regression against origin/main: contract work named in the title is stored
// as full time when the board says "full-time".
func TestBughuntR18BContractTitle(t *testing.T) {
	for _, title := range []string{
		"6 month contract - Data Analyst",
		"QA Tester (Short-term contract)",
		"QA Tester - Long Term Contract",
		"Contractor - Frontend",
	} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != model.EmploymentContract {
			t.Errorf("%q = %s, want contract", title, got)
		}
	}
}

// Guard, passes today: the other side of the rule must stay.
func TestBughuntR18BContractField(t *testing.T) {
	for _, title := range []string{"Contract Manager", "Smart Contract Engineer", "Vendor Contract Analyst"} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != model.EmploymentFullTime {
			t.Errorf("%q = %s, want full_time", title, got)
		}
	}
}
