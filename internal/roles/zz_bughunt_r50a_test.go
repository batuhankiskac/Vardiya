// file: internal/roles/zz_bughunt_r50a_test.go
package roles

import "testing"

// The rules of round 49 stand before teaching, trades, software and sales, so
// the subject of a job wins over the job.
func TestR50SubjectIsNotTheJob(t *testing.T) {
	for title, want := range map[string]string{
		// controls
		"İnşaat Mühendisi":              Engineering,
		"Civil Engineer":                Engineering,
		"Sosyal Güvenlik Uzmanı":        Public,
		"Food Scientist":                Engineering,
		"Matematik Öğretim Üyesi":       Education,
		"Harita Mühendisliği Teknikeri": Manufacturing,

		"Araştırma Görevlisi (İnşaat Mühendisliği)":   Education,
		"Öğretim Üyesi - İnşaat Mühendisliği":         Education,
		"Lecturer in Civil Engineering":               Education,
		"İş ve Sosyal Güvenlik Hukuku Öğretim Üyesi":  Education,
		"Civil Engineering Technician":                Manufacturing,
		"Software Engineer - Civil Engineering Tools": Software,
		"Civil Engineering Recruitment Consultant":    HRAdmin,
		"Civil Engineering Sales Manager":             SalesMarket,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %s, want %s", title, got, want)
		}
	}
}
