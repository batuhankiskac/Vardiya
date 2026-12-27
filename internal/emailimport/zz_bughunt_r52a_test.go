// file: internal/emailimport/zz_bughunt_r52a_test.go
package emailimport

import "testing"

// A place whose name begins like "day", "event" or "call", or a ward for
// assessments, is no trial: the mail offers the job.
func TestR52OfferAtAPlaceNamedLikeATrial(t *testing.T) {
	for _, c := range []struct {
		offer bool
		end   string
	}{
		{true, "as a Nurse."},                                     // control
		{true, "at our Leeds plant as a Nurse."},                  // control
		{false, "for a trial shift on 5 January."},                // control
		{false, "as a Nurse for an assessment day on 5 January."}, // control
		{false, "as a Nurse for an interview on Monday."},         // control
		{true, "at our Dayton plant as a Welder."},
		{true, "at Eventbrite as an Accountant."},
		{true, "at the Callaway store as a Sales Assistant."},
		{true, "as a Nurse on our Acute Medical Assessment Unit."},
		{true, "as a Nurse at the Assessment and Treatment Centre."},
		{true, "as a Researcher on the trial in Leeds."},
		{true, "as a Nurse for a clinical trial in Leeds."},
		{false, "as a Nurse for a trial."},
		{false, "as a Nurse for a paid one day trial in Leeds."},
		{false, "as a Nurse for a short trial on 5 January."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
			Text: "We are pleased to offer you the opportunity to join our team " + c.end + " You will receive your offer letter tomorrow."})
		if (string(r.Kind) == "offer") != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.end, r.Kind, c.offer)
		}
	}
}
