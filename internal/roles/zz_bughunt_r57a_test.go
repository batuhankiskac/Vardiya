package roles

import "testing"

// "Recruiter" behind a job names who posted it, whatever the job is.
func TestR57AJobBeforeARecruiter(t *testing.T) {
	for title, want := range map[string]string{
		"Healthcare - Recruiter":           HRAdmin,     // control
		"Software Engineer, Recruiter":     Software,    // control
		"Healthcare Assistant - Recruiter": Healthcare,  // control
		"Kasiyer (Recruiter)":              Hospitality, // control
		"Paramedic - Recruiter":            Healthcare,
		"Care Worker - Recruiter":          Healthcare,
		"Support Worker, Recruiter":        Healthcare,
		"Bartender / Recruiter":            Hospitality,
		"Doktor - Recruiter":               Healthcare,
		"Bakıcı - Recruiter":               Healthcare,
		"Forklift Operatörü - Recruiter":   Manufacturing,
		"Kaynakçı - Recruiter":             Manufacturing,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %q, want %q", title, got, want)
		}
	}
}
