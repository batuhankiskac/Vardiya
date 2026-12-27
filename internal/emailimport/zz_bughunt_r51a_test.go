// file: internal/emailimport/zz_bughunt_r51a_test.go
package emailimport

import "testing"

// A trial or an interview is no offer when the job is named before it either.
func TestR51TrialNamedAfterTheJob(t *testing.T) {
	for _, c := range []struct {
		offer bool
		end   string
	}{
		{true, "as a Nurse."},                      // control
		{true, "as a Nurse on night shifts."},      // control
		{true, "as a Barista for 3 days a week."},  // control
		{false, "for a trial shift on 5 January."}, // control
		{false, "as a Nurse for a trial shift on 5 January."},
		{false, "as a Barista for a one-day trial."},
		{false, "as a Nurse for an interview on Monday."},
		{false, "for two days next week."},
		{false, "for a few shifts next week."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
			Text: "We are pleased to offer you the opportunity to join our team " + c.end + " You will receive your offer letter tomorrow."})
		if (string(r.Kind) == "offer") != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.end, r.Kind, c.offer)
		}
	}
}
