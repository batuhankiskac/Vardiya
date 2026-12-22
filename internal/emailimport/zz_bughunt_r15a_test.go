package emailimport

import "testing"

func r15a(t *testing.T, want ResponseKind, subject string, bodies ...string) {
	t.Helper()
	for _, b := range bodies {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: subject, Text: "Dear Ada,\n\n" + b + "\n\nBest regards"})
		if r.Kind != want {
			t.Errorf("got %q want %q: [%s] %s", r.Kind, want, subject, b)
		}
	}
}

// The sentence with the offer also holds "was", "were" or "thank".
func TestBughuntR15AOfferInPoliteSentence(t *testing.T) {
	r15a(t, ResponseOffer, "Your application",
		"We were very impressed with your interview and are pleased to offer you the position of Data Analyst. Please note that we cannot offer this role fully remotely.",
		"It was a pleasure meeting you, and we are delighted to offer you the Data Analyst position. We are unable to offer the role on a part-time basis.")
	r15a(t, ResponseInterview, "Your application",
		"We were impressed by your CV and would like to invite you to an interview. Please note that we cannot offer this role remotely.",
		"Thank you for your application; we would like to invite you to an interview on Monday. We are unable to offer this position remotely.")
	r15a(t, ResponseInterview, "Başvurunuz hakkında",
		"Başvurunuz için teşekkür eder, sizi mülakata davet etmek isteriz. Maaş aralığı için şimdiden teklif veremiyoruz.")
}

func TestBughuntR15AOfferInPoliteSentenceMakeOffer(t *testing.T) {
	r15a(t, ResponseOffer, "Your application",
		"You were our top candidate and we are excited to offer you the job. We are not able to make a better offer on salary.")
}

// A rejection that names an offer to someone else, a past invitation or the future.
func TestBughuntR15ARejectionOtherOffer(t *testing.T) {
	r15a(t, ResponseRejected, "Your application",
		"We have offered the job to someone else. We are unable to offer you a position at this time.",
		"We have decided to extend an offer to another candidate for the position.",
		"We are unable to offer you the role at this time. We would love to offer you a position in the future.")
}

func TestBughuntR15ARejectionPastInvitation(t *testing.T) {
	r15a(t, ResponseRejected, "Your interview",
		"We invited you to an interview on 3 May. After careful review, we cannot offer you the role.")
	r15a(t, ResponseRejected, "Başvurunuz hakkında",
		"Sizi mülakata davet etmiştik. Bu pozisyon için size teklif sunamıyoruz.")
}

func TestBughuntR15AAckEveryApplicant(t *testing.T) {
	r15a(t, ResponseReceived, "Your application",
		"We have received your application. Due to the volume, we are not able to offer every applicant an interview.",
		"We have received your application. We are unable to offer an interview to every applicant.",
		"We have received your application. We are unable to invite every applicant to an interview.")
}
