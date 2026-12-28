package emailimport

import "testing"

// "A paid trial project" is a try-out, as a trial day is; "a risk assessment project" is the work.
func TestR58ATrialProjectIsNoOffer(t *testing.T) {
	for _, c := range []struct {
		offer bool
		end   string
	}{
		{true, "as a Developer."},                                    // control
		{true, "as a Paralegal on our trial preparation team."},      // control
		{true, "as an Engineer for a fire risk assessment company."}, // control
		{false, "as a Developer for a paid trial day."},              // control
		{false, "as a Developer for a paid trial week."},             // control
		{false, "as a Developer for a paid trial project."},
		{false, "as a Developer for a paid trial project next week."},
		{false, "as a Developer for a trial project on Monday."},
		{false, "as a Chef for a paid trial dinner service on Friday."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
			Text: "We are pleased to offer you the opportunity to join our team " + c.end + " You will receive your offer letter tomorrow."})
		if (r.Kind == ResponseOffer) != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.end, r.Kind, c.offer)
		}
	}
	// Without a word about an offer letter.
	r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
		Text: "We are happy to offer you the opportunity to join our team as a Developer for a paid trial project. If it goes well, we will send you an offer."})
	t.Logf("other wording: %q", r.Kind)
}
