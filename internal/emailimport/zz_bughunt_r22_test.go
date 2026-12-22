package emailimport

import "testing"

// EM-82 to EM-84: wording that round 21 added and that caught its neighbours,
// and common plain answers that were still missed.
func TestBughuntR22Wording(t *testing.T) {
	for _, c := range [][3]string{
		{"received", "Application received", "We received your application. Please note that if the position is filled, we will close your application."},
		{"received", "Application received", "Thank you for applying. Should the position be filled before we review your profile, we will close your application automatically."},
		{"rejected", "Update", "We are closing your application because the position has been withdrawn."},
		{"rejected", "Update", "If you have wondered about the delay: we will not be taking your application further."},
		{"none", "Interview prep", "Our team is moving to a new office with other companies, so please come to the new address for your interview."},
		{"none", "Reference", "We have decided to go with the candidate that you recommended for the design role. Thank you for the referral!"},
		{"rejected", "Update", "We chose to go with another senior developer for this role."},
		{"none", "Kariyer bülteni", "Pozisyon kapandı mı? Kapanan ilanlar için benzer ilanlara göz at."},
		{"rejected", "Başvurunuz", "Başvurunuzu değerlendirdik fakat profilinizi bu rol için uygun bulmadık."},
		{"interview", "Next step", "Please book a time for your first interview using this link."},
		{"interview", "Application update", "Congratulations, you have been selected for the next round! Pick a slot for a video interview."},
		{"received", "Thanks", "Thank you for applying. If you have been selected for the next round, we will let you know."},
		{"none", "Feedback", "Please choose a time slot to talk about your interview feedback."},
	} {
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: c[1], Text: c[2]})
		got := string(r.Kind)
		if !ok {
			got = "none"
		}
		if got != c[0] {
			t.Errorf("got %s, want %s: %s", got, c[0], c[2])
		}
	}
}
