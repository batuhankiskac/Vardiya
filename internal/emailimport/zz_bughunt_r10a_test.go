package emailimport

import "testing"

func TestBughuntR10ARejectionWithCandidates(t *testing.T) {
	for _, b := range []string{
		"We had many qualified candidates and you have not been selected for an interview.",
		"Thank you for applying. Among all the candidates who applied, your application has not been selected for the next round of interviews.",
		"Thank you for taking the time to interview with us. We will not be able to offer you a traineeship this year.",
		"Thank you for the interview. We won't be able to offer you a spot on our team this time.",
	} {
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application", Text: "Dear Ada,\n\n" + b + "\n\nBest regards"})
		if r.Kind != ResponseRejected {
			t.Errorf("got %q ok=%v, want rejected: %s", r.Kind, ok, b)
		}
	}
}
