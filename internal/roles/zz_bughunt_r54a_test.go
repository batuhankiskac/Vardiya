// file: internal/roles/zz_bughunt_r54a_test.go
package roles

import "testing"

func TestR54ARecruiterBehindAHyphen(t *testing.T) {
	for title, want := range map[string]string{
		"Healthcare Recruiter":               HRAdmin,  // control
		"Software Engineer, Recruiter Tools": Software, // control
		"Backend Engineer (Recruiter Team)":  Software, // control
		"Full-time Healthcare Recruiter":     HRAdmin,
		"Entry-Level Sales Recruiter":        HRAdmin,
		"Remote - Nurse Recruiter":           HRAdmin,
		"(Senior) Software Recruiter":        HRAdmin,
		"Contract - Software Recruiter":      HRAdmin,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %q, want %q", title, got, want)
		}
	}
}
