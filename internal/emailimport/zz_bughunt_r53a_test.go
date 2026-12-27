// file: internal/emailimport/zz_bughunt_r53a_test.go
package emailimport

import "testing"

// Another word before "assessment", or the plural "interviews", made an
// invitation an offer; a job "on a trial basis" is an offer.
func TestR53InvitationsBehindTheJob(t *testing.T) {
	for _, c := range []struct {
		offer bool
		end   string
	}{
		{true, "as a Chef."},                                 // control
		{false, "as a Chef for an assessment on Monday."},    // control
		{false, "as a Chef for a group interview."},          // control
		{false, "as a Chef for a paid one day trial."},       // control
		{true, "as a Nurse for a clinical trial in Leeds."},  // control
		{true, "as a Nurse on our Medical Assessment Unit."}, // control
		{false, "as a Chef for an online assessment."},
		{false, "as a Chef for a practical assessment on Monday."},
		{false, "as a Chef for interviews next week."},
		{false, "as a Chef for a cooking trial on Friday."},
		{false, "as a Chef for our assessment centre on Monday."},
		{true, "as a Chef on a trial basis for three months."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
			Text: "We are pleased to offer you the opportunity to join our team " + c.end + " You will receive your offer letter tomorrow."})
		if (string(r.Kind) == "offer") != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.end, r.Kind, c.offer)
		}
	}
}
