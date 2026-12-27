// file: internal/apply/zz_bughunt_r53a_test.go
package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The verb "drive" is no question about a licence.
func TestR53DriveIsNoLicenceQuestion(t *testing.T) {
	var def questionDef
	for _, q := range profileQuestions {
		if q.Key == QDrivingLicence {
			def = q.questionDef
		}
	}
	for question, want := range map[string]bool{
		"Do you have a driving licence?":                   true,  // control
		"Do you drive?":                                    true,  // control
		"Can you drive a car?":                             true,  // control
		"What is driving you to change your career?":       false, // control
		"How would you drive sales growth in this region?": false,
		"Describe how you drive change in a team.":         false,
		"Do you have experience with Google Drive?":        false,
	} {
		p := &profile.Profile{Answers: []profile.Answer{{ID: "a1", Question: question, Answer: "By visiting every customer once a month."}}}
		if _, ok := matchBank(p, def, "en", map[string]bool{}); ok != want {
			t.Errorf("licence answered by %q = %v, want %v", question, ok, want)
		}
	}
}
