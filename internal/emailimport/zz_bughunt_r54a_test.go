// file: internal/emailimport/zz_bughunt_r54a_test.go
package emailimport

import "testing"

// What follows "a trial" does not make it a job.
func TestR54ATrialWithMoreWordsBehindIt(t *testing.T) {
	for _, c := range []struct {
		offer bool
		end   string
	}{
		{true, "as a Chef."},                                   // control
		{false, "as a Chef for a trial."},                      // control
		{false, "as a Chef for a paid trial on Monday."},       // control
		{true, "as a Nurse for a clinical trial in Leeds."},    // control
		{true, "as a Nurse on our Medical Assessment Unit."},   // control
		{true, "as a Chef on a trial basis for three months."}, // control
		{false, "as a Chef for a paid trial with our head chef on Monday."},
		{false, "as a Chef for a two-hour trial starting at 9."},
		{false, "as a Chef for a trial from 9 to 12 on Monday."},
		{false, "as a Chef for a trial before we make a decision."},
		{false, "as a Chef for an assessment with our manager."},
		{false, "as a Clinical Trial Assistant for an interview on Monday."},
		{false, "as a Research Nurse for a trial shift on our clinical trial unit."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
			Text: "We are pleased to offer you the opportunity to join our team " + c.end + " You will receive your offer letter tomorrow."})
		if (string(r.Kind) == "offer") != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.end, r.Kind, c.offer)
		}
	}
}
