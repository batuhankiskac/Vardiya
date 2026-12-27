// file: internal/roles/zz_bughunt_r52a_test.go
package roles

import "testing"

// The rule for engineers whose place follows must not hide another job.
func TestR52AnotherJobBehindTheEngineer(t *testing.T) {
	for title, want := range map[string]string{
		"Civil Engineer, Hospital Projects":  Engineering, // control
		"İnşaat Mühendisi (Hastane Projesi)": Engineering, // control
		"Mechanical Engineer Recruiter":      HRAdmin,     // control
		"Civil Engineering Teacher":          Education,   // control
		"Civil Engineer Recruiter":           HRAdmin,     // wrong before round 51 too
		"Civil Engineer / Lecturer":          Education,
		"İnşaat Mühendisi Öğretim Görevlisi": Education,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %s, want %s", title, got, want)
		}
	}
}
