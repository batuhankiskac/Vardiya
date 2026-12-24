package collect

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// "Member of Technical Staff" is what some employers call everybody: with the
// occupation beside it the posting became senior and was excluded for beginners.
func TestBughuntR40ATechnicalStaffIsNoLevel(t *testing.T) {
	for title, want := range map[string]string{
		"Member of Technical Staff, Software Engineer":        "",
		"Software Engineer, Member of Technical Staff":        "",
		"Member of Technical Staff (Research Engineer)":       "",
		"Senior Member of Technical Staff, Software Engineer": "senior",
		"Staff Software Engineer":                             "senior",
		"Software Engineer, Staff":                            "senior",
		"Technical Staff Engineer":                            "senior",
	} {
		if got := ClassifySeniority(title, model.EmploymentUnknown); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}
