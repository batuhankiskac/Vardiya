package emailimport

import "testing"

func r16a(t *testing.T, want ResponseKind, subject string, bodies ...string) {
	t.Helper()
	for _, b := range bodies {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: subject, Text: "Dear Ada,\n\n" + b + "\n\nBest regards,\nAcme HR"})
		if r.Kind != want {
			t.Errorf("got %q want %q: %s", r.Kind, want, b)
		}
	}
}

// Regression of EM-35: a reply deadline on a real offer.
func TestBughuntR16AOfferWithDeadline(t *testing.T) {
	r16a(t, ResponseOffer, "Your application",
		"We are pleased to offer you the position of Data Analyst. Please reply by Friday; after that date we will offer the role to another candidate.",
		"We are delighted to offer you the Data Analyst role. The offer is valid until 5 May, after which we may offer the position to other candidates.")
}

// Regression of EM-36: the sentence dropped as "not everyone" is the rejection.
func TestBughuntR16ARejectionEveryCandidate(t *testing.T) {
	r16a(t, ResponseRejected, "Your application",
		"Thank you for applying to Acme. We could not invite every candidate and have decided to move forward with other candidates. We wish you all the best.",
		"Thank you for applying. Although we were impressed, we cannot take all candidates forward, and we have decided not to proceed.",
		"Thank you for applying to Acme. Unfortunately, we are unable to offer a position to every candidate. We wish you success in your job search.")
}

// The Turkish form of EM-35: read as an offer.
func TestBughuntR16ATurkishOfferToOther(t *testing.T) {
	r16a(t, ResponseRejected, "Başvurunuz hakkında",
		"Başvurunuz için teşekkür ederiz. Pozisyon için başka bir adaya teklif yaptık.",
		"Görüşmemiz için teşekkür ederiz. İş teklifini başka bir adaya sunduk. Kariyerinizde başarılar dileriz.")
}

// The Turkish form of EM-36: an acknowledgement read as a rejection.
func TestBughuntR16ATurkishAckEveryApplicant(t *testing.T) {
	r16a(t, ResponseReceived, "Başvurunuz alındı",
		"Başvurunuz tarafımıza ulaşmıştır. Yoğunluk nedeniyle maalesef tüm adaylara geri dönüş yapamıyoruz. Uygun görülen adaylarla iletişime geçilecektir.",
		"Başvurunuz alınmıştır. Yoğun başvuru nedeniyle tüm adayları mülakata davet edemiyoruz.")
}

// EM-34 is still open for "We were delighted to meet you ...".
func TestBughuntR16AOfferAfterDelightedToMeet(t *testing.T) {
	r16a(t, ResponseOffer, "Your application",
		"We were delighted to meet you last week and would like to offer you the position of Data Analyst. We are unable to offer the role remotely.")
}
