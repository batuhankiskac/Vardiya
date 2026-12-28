package roles

import "testing"

// The department before the job is not the job.
func TestR56ADepartmentBeforeARecruiter(t *testing.T) {
	for title, want := range map[string]string{
		"Healthcare Recruiter":                       HRAdmin,  // control
		"Remote - Nurse Recruiter":                   HRAdmin,  // control
		"IT - Recruiter":                             HRAdmin,  // control
		"Software Engineer, Recruiter":               Software, // control
		"Sales - Recruiter":                          HRAdmin,
		"Healthcare - Recruiter":                     HRAdmin,
		"Marketing - Senior Recruiter":               HRAdmin,
		"Finance & Accounting - Recruiter":           HRAdmin,
		"Software Engineering - Technical Recruiter": HRAdmin,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %q, want %q", title, got, want)
		}
	}
}
