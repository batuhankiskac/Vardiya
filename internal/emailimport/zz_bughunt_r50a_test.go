// file: internal/emailimport/zz_bughunt_r50a_test.go
package emailimport

import "testing"

// The working hours of the job do not make its offer a day on trial.
func TestR50OfferNamesTheWorkingHours(t *testing.T) {
	const tail = " You will receive your offer letter tomorrow."
	for _, c := range []struct {
		offer bool
		text  string
	}{
		{true, "We are pleased to offer you the opportunity to join our team as a Nurse."},                      // control
		{false, "We are pleased to offer you the opportunity to join our team for a trial shift on 5 January."}, // control
		{false, "We are pleased to offer you the opportunity to join our team for an interview on 5 January."},  // control
		{true, "We are pleased to offer you the opportunity to join our team as a Nurse on night shifts."},
		{true, "We are pleased to offer you the opportunity to join our team as a Support Agent on the night shift."},
		{true, "We are delighted to offer you the opportunity to join our team as a Barista for 3 days a week."},
		{true, "We are pleased to extend you the opportunity to join our team as a Backend Developer."},
		{true, "We are pleased to offer you this opportunity to join our team as a Backend Developer."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application", Text: c.text + tail})
		if (string(r.Kind) == "offer") != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.text, r.Kind, c.offer)
		}
	}
}
