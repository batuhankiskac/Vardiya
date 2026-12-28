// file: internal/emailimport/zz_bughunt_r55a_test.go
package emailimport

import "testing"

// "Trial" and "assessment" are also the work, the team or the way of employment.
func TestR55ATrialThatIsTheJob(t *testing.T) {
	for _, c := range []struct {
		offer bool
		end   string
	}{
		{true, "as a Chef."}, // control
		{true, "as a Nurse for a clinical trial in Leeds."},      // control
		{true, "as a Social Worker in our assessment team."},     // control
		{false, "as a Chef for a trial with our head chef."},     // control
		{false, "as a Chef for a paid trial on Monday."},         // control
		{false, "as a Chef for an assessment with our manager."}, // control
		{true, "as a Paralegal on our trial preparation team."},
		{true, "as a Teacher for our assessment programme."},
		{true, "as a Statistician on our trial design group."},
		{true, "as an Environmental Consultant for our impact assessment projects."},
		{true, "as a Site Manager for a vaccine trial starting in May."},
		{true, "as a Chef on a three-month trial with full pay."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
			Text: "We are pleased to offer you the opportunity to join our team " + c.end + " You will receive your offer letter tomorrow."})
		if (r.Kind == ResponseOffer) != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.end, r.Kind, c.offer)
		}
	}
}
