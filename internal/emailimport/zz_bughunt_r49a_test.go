// file: internal/emailimport/zz_bughunt_r49a_test.go
package emailimport

import "testing"

func TestR49ChanceToJoinForADayIsNoOffer(t *testing.T) {
	for _, c := range []struct {
		offer bool
		text  string
	}{
		{true, "We are delighted to offer you the opportunity to join our team in the position of Nurse. HR will send you the offer letter this week."}, // control
		{true, "We are pleased to offer you the opportunity to join us as a Nurse. You will receive your offer letter tomorrow."},                       // control
		{false, "We are pleased to offer you an interview on 5 January. You will receive an offer letter within a week of a successful interview."},     // control
		{false, "We are pleased to offer you the opportunity to join our team for an interview on 5 January. You will receive an offer letter within a week of a successful interview."},
		{false, "We are pleased to offer you the opportunity to join our team for a trial shift on 5 January. After the trial shift you will receive an offer letter."},
		{false, "Thank you for your application. We are happy to offer nurses the chance to join our growing team. If your interview goes well, you will receive an offer letter within a week."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application", Text: c.text})
		if (string(r.Kind) == "offer") != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.text, r.Kind, c.offer)
		}
	}
}
