package emailimport

import "testing"

func r8(t *testing.T, want ResponseKind, subj string, bodies ...string) {
	t.Helper()
	for _, b := range bodies {
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: subj, Text: "Dear Ada,\n\n" + b + "\n\nBest regards"})
		if r.Kind != want {
			t.Errorf("got %q ok=%v, want %q: %s", r.Kind, ok, want, b)
		}
	}
}

func TestBughuntR8ADeclineReadAsOffer(t *testing.T) {
	r8(t, ResponseRejected, "Your application",
		"Thank you for applying. We won't be able to offer you the position at this time.",
		"Thank you for your time. We are not in a position to offer you the role.",
		"Thank you for your interest. We will not be able to offer you a position at this time.",
		"You have not been selected for an interview.")
}

func TestBughuntR8AInviteReadAsRejection(t *testing.T) {
	r8(t, ResponseInterview, "Your application",
		"We are pleased to invite you to an interview on Tuesday. If you cannot make it, we can offer you another slot.")
}

func TestBughuntR8AAckReadAsInterview(t *testing.T) {
	r8(t, ResponseReceived, "Thank you for applying",
		"Thank you for applying. If your background is a good fit, we will contact you to schedule an interview.",
		"Thank you for applying. If we decide to move forward, a recruiter will reach out to schedule an interview.",
		"Thank you for applying. If your experience meets our requirements, we will contact you to schedule an interview.")
	r8(t, ResponseReceived, "Başvurunuz için teşekkürler",
		"Başvurunuz için teşekkür ederiz. Değerlendirme sonucunda uygun olmanız durumunda mülakat planlamak için sizinle iletişime geçeceğiz.",
		"Başvurunuz için teşekkür ederiz. Ön değerlendirmeyi geçmeniz halinde sizi mülakata davet edeceğiz.",
		"Başvurunuz için teşekkür ederiz. Aradığımız kriterlere uymanız durumunda mülakat için davet edileceksiniz.")
}

func TestBughuntR8AInviteDropped(t *testing.T) {
	r8(t, ResponseInterview, "Your application",
		"We would like to invite you to an interview, if you are still interested please select a time slot.",
		"We'd like to schedule an interview with you, please let me know if there is a suitable time.")
	r8(t, ResponseInterview, "Başvurunuz",
		"Başvurunuzu inceledik, uygunsanız sizinle Salı günü bir mülakat planlamak isteriz.",
		"Başvurunuz için teşekkür ederiz, uygun olursanız sizi Perşembe günü mülakata davet etmek isteriz.")
}

func TestBughuntR8AFraudJobDropped(t *testing.T) {
	r8(t, ResponseInterview, "Your application",
		"We are delighted to invite you to an interview for the Payment Fraud Analyst position.",
		"We are delighted to invite you to an interview for the Fraud & Payments Analyst position.",
		"Dolandırıcılık ve Kara Para Aklama Önleme Uzmanı pozisyonu için sizi mülakata davet ediyoruz.")
	r8(t, ResponseRejected, "Your application",
		"Thank you for your interest in the Payment Fraud Analyst role, but we have decided not to move forward with your application.")
}
