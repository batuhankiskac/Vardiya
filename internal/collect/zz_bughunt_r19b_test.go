package collect

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// "(Contractor)" and "6-Month Contract ..." stayed full time on a board that
// labels everything so.
func TestBughuntR19BContractTitles(t *testing.T) {
	for title, want := range map[string]model.EmploymentType{
		"Data Analyst (Contractor)":         model.EmploymentContract,
		"Data Analyst - Contractor":         model.EmploymentContract,
		"Contractor, Data Analyst":          model.EmploymentContract,
		"6-Month Contract Data Analyst":     model.EmploymentContract,
		"Data Analyst (Contract, Remote)":   model.EmploymentContract,
		"Contractor Safety Specialist":      model.EmploymentFullTime,
		"Contractor Relations Manager":      model.EmploymentFullTime,
		"General Contractor Sales Lead":     model.EmploymentFullTime,
		"Contract / Procurement Specialist": model.EmploymentFullTime,
		"Legal Counsel, Contracts":          model.EmploymentFullTime,
	} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != want {
			t.Errorf("%q: %s, want %s", title, got, want)
		}
	}
}

func TestBughuntR19BSaoPaulo(t *testing.T) {
	for _, in := range []string{"São Paulo, Brazil", "Sao Paulo", "Remote - São Paulo"} {
		if city, country := contract.ResolvePlace(in, "", ""); city != "São Paulo" || country != "BR" {
			t.Errorf("%q: %q %q", in, city, country)
		}
	}
}
