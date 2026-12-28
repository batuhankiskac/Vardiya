// file: internal/roles/zz_bughunt_r55a_test.go
package roles

import "testing"

// A title that ends with "recruiter" may name the product or who posted it.
func TestR55AJobBeforeARecruiter(t *testing.T) {
	for title, want := range map[string]string{
		"Remote - Nurse Recruiter":               HRAdmin,  // control
		"Contract - Software Recruiter":          HRAdmin,  // control
		"Software Engineer, Recruiter Tools":     Software, // control
		"Full Stack Engineer (Recruiter)":        Software, // control
		"Software Engineer, Recruiter":           Software,
		"Frontend Developer, Recruiter - Remote": Software,
		"Product Manager, LinkedIn Recruiter":    "product-design",
		"Nurse - posted by recruiter":            Healthcare,
		"Java Developer - apply via recruiter":   Software,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %q, want %q", title, got, want)
		}
	}
}
