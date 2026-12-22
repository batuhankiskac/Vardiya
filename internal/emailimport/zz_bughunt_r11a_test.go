package emailimport

import "testing"

func r11aClass(t *testing.T, want ResponseKind, bodies ...string) {
	t.Helper()
	for _, b := range bodies {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application", Text: "Dear Ada,\n\n" + b + "\n\nBest regards"})
		if r.Kind != want {
			t.Errorf("got %q, want %q: %s", r.Kind, want, b)
		}
	}
}

// The standard line of an acknowledgement about the candidates who hear nothing.
func TestBughuntR11AAckReadAsRejection(t *testing.T) {
	r11aClass(t, ResponseReceived,
		"Thank you for applying to Acme. We have received your application. Candidates who do not hear from us within four weeks have not been selected.",
		"We have received your application. Applicants not contacted within 30 days have not been selected.")
}

func TestBughuntR11ADeclinedPerkReadAsRejection(t *testing.T) {
	r11aClass(t, ResponseOffer,
		"We are pleased to offer you the position. We can't offer you a company car, but there is a travel allowance.")
}
