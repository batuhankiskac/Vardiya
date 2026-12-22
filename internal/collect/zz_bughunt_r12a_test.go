package collect

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR12AContract(t *testing.T) {
	for s, want := range map[string]model.EmploymentType{
		"Contract - Software Engineer": "contract", "Software Engineer [Contract]": "contract", "Software Engineer / Contract": "contract",
		"Software Engineer (Remote, Contract)": "contract", "Software Engineer - 6 Month Contract": "contract", "Software Engineer (6-month contract)": "contract",
		"Software Engineer (12 Months Contract)": "contract", "Software Engineer: Contract": "contract", "Software Engineer - Contract to Hire": "contract",
		"Contract Manager": "full_time", "Specialist, Contract & Procurement": "full_time", "Manager, Contract Law": "full_time", "Manager - Contract Administration": "full_time",
	} {
		if g := ClassifyEmployment(s, model.EmploymentFullTime); g != want {
			t.Errorf("%q: %s want %s", s, g, want)
		}
	}
}
