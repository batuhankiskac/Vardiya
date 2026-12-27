// file: internal/roles/zz_bughunt_r53a_test.go
package roles

import "testing"

func TestR53TheJobBeforeItsTeamOrPlace(t *testing.T) {
	for title, want := range map[string]string{
		"Technical Recruiter":                           HRAdmin,     // control
		"Healthcare Recruiter":                          HRAdmin,     // control
		"Civil Engineer, Hospital Projects":             Engineering, // control
		"İnşaat Mühendisi (Şehir Hastanesi Projesi)":    Engineering, // control
		"Civil Engineer / Lecturer":                     Education,   // control
		"Software Engineer, Recruiter Tools":            Software,
		"Backend Engineer (Recruiter Team)":             Software,
		"Account Executive, Recruiter Solutions":        SalesMarket,
		"İnşaat Mühendisi - Ankara Şehir Hastanesi":     Engineering,
		"İnşaat Mühendisi (Hastane Şantiyesi)":          Engineering,
		"İnşaat Mühendisi - Hastane Projesi - Ankara":   Engineering,
		"Civil Engineer - St Mary's Hospital Project":   Engineering,
		"Civil Engineer, Hospital Projects (Full-time)": Engineering,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %q, want %q", title, got, want)
		}
	}
}
