// file: internal/grounding/zz_bughunt_r51a_test.go
package grounding

import "testing"

// Ordinals of a school class or a year of study support its number.
func TestR51OrdinalOfAYearOfStudy(t *testing.T) {
	for _, c := range []struct {
		text, num string
		want      bool
	}{
		{"Sekizinci sınıf", "8", true},                    // control
		{"fifth graders", "5", true},                      // control
		{"worked with third-party suppliers", "3", false}, // control
		{"Third-year nursing student", "3", true},
		{"in the fourth year of my degree", "4", true},
		{"üçüncü ve dördüncü sınıf öğrencileri", "3", true},
		{"taught sixth and seventh grade", "6", true},
	} {
		if got := GroundNumbers(c.text)[c.num]; got != c.want {
			t.Errorf("%q supports %s: %v, want %v", c.text, c.num, got, c.want)
		}
	}
}
