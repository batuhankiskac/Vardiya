package roles

import "testing"

// A field in front of "Recruiter" is no job, also when the list of fields lacks it.
func TestR58AFieldBeforeARecruiter(t *testing.T) {
	for title, want := range map[string]string{
		"Healthcare - Recruiter":       HRAdmin,    // control
		"Data - Recruiter":             HRAdmin,    // control
		"Machine Learning Recruiter":   HRAdmin,    // control
		"Paramedic - Recruiter":        Healthcare, // control
		"Social Worker - Recruiter":    Public,     // control
		"Machine Learning - Recruiter": HRAdmin,
		"Social Work - Recruiter":      HRAdmin,
		"Electrical - Recruiter":       HRAdmin,
		"Robotics - Recruiter":         HRAdmin,
		"QA - Recruiter":               HRAdmin,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %q, want %q", title, got, want)
		}
	}
}
