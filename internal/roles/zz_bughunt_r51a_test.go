package roles

import "testing"

// The place of an engineer's project is not the job.
func TestR51EngineerAtAHospital(t *testing.T) {
	for title, want := range map[string]string{
		"Hastane Müdürü":                      Healthcare, // control
		"Lecturer in Civil Engineering":       Education,  // control
		"İnşaat Mühendisi (Hastane Projesi)":  Engineering,
		"Civil Engineer, Hospital Projects":   Engineering,
		"Food Scientist - Clinical Nutrition": Engineering,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%q is %s, want %s", title, got, want)
		}
	}
}
