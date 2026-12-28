package emailimport

import "testing"

// A company, a business or a site for assessments is where the job is.
func TestR57AJobAtAnAssessmentCompany(t *testing.T) {
	for _, c := range []struct {
		offer bool
		end   string
	}{
		{true, "as a Chef."}, // control
		{true, "as a Paralegal on our trial preparation team."},      // control
		{false, "as a Teacher for our trial lesson on Monday."},      // control
		{false, "as a Driver for a road risk assessment on Monday."}, // control
		{true, "as an Engineer for a fire risk assessment company."},
		{true, "as an Analyst for a risk assessment project."},
		{true, "as an Administrator for our assessment business."},
		{true, "as a Nurse at our trial site in Leeds."},
		{true, "as a Coordinator for our trial operations."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
			Text: "We are pleased to offer you the opportunity to join our team " + c.end + " You will receive your offer letter tomorrow."})
		if (r.Kind == ResponseOffer) != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.end, r.Kind, c.offer)
		}
	}
}
