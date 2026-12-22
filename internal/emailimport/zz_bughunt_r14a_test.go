package emailimport

import "testing"

func r14aClass(t *testing.T, want ResponseKind, subject string, bodies ...string) {
	t.Helper()
	for _, b := range bodies {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: subject, Text: "Dear Ada,\n\n" + b + "\n\nBest regards"})
		if r.Kind != want {
			t.Errorf("got %q, want %q: [%s] %s", r.Kind, want, subject, b)
		}
	}
}

// A rejection after the interview names the earlier interview or invitation.
func TestBughuntR14ARejectionAfterInterview(t *testing.T) {
	r14aClass(t, ResponseRejected, "Re: Interview invitation - Data Analyst",
		"Thank you for your time. We are not able to offer you the position.",
		"Thank you for meeting us. We are unable to offer you the role.")
	r14aClass(t, ResponseRejected, "Your application",
		"Thank you for accepting our invitation to interview. After careful consideration we are unable to offer you the position.",
		"We were pleased to invite you to an interview last week. After careful consideration we cannot offer you the role.",
		"Thank you for attending the interview. We are not able to offer you the position.",
		"Thank you for taking the time to interview with us. We cannot offer you a position at this time.",
		"Thank you for your interest in a job offer from Acme. We are unable to offer you a role.")
}

// The limit next to a real offer, worded with "make" or "extend".
func TestBughuntR14AOfferWithLimit(t *testing.T) {
	r14aClass(t, ResponseOffer, "Your application",
		"We are pleased to offer you the position. We are not able to make a higher offer.",
		"We are pleased to offer you the position. Please note that we cannot extend the offer beyond 15 January.",
		"We are pleased to offer you the position. We cannot make changes to the offer.",
		"Size iş teklifi sunmaktan mutluluk duyuyoruz. Daha yüksek bir ücret teklifi yapamıyoruz.")
	r14aClass(t, ResponseInterview, "Your application",
		"We would like to invite you to an interview. We cannot offer alternative interview dates.",
		"We would like to invite you to an interview on Monday. We are unable to offer another interview time.",
		"Sizi mülakata davet ediyoruz. Uzaktan çalışma teklif edemiyoruz.")
}

func TestBughuntR14AAckFeedback(t *testing.T) {
	r14aClass(t, ResponseReceived, "Your application",
		"We have received your application. Please note that we cannot offer interview feedback.",
		"We have received your application. We are unable to offer interview feedback to every candidate.",
		"We have received your application. We are not able to offer travel expenses for interviews.",
		"We have received your application. We are unable to offer online interviews.",
		"We have received your application. We cannot offer visa sponsorship for this role.")
}
