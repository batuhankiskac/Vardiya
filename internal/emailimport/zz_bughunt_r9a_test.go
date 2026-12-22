package emailimport

import "testing"

func r9(t *testing.T, want ResponseKind, subj string, bodies ...string) {
	t.Helper()
	for _, b := range bodies {
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: subj, Text: "Dear Ada,\n\n" + b + "\n\nBest regards"})
		if r.Kind != want {
			t.Errorf("got %q ok=%v, want %q: %s", r.Kind, ok, want, b)
		}
	}
}

func TestBughuntR9AAckReadAsRejection(t *testing.T) {
	r9(t, ResponseReceived, "Your application",
		"Thank you for applying to Acme. We will review your application. Candidates who have not been selected will be notified by email.",
		"We have received your application. Candidates who have not been selected will be notified by email.")
}

func TestBughuntR9AFraudNoticeReadAsOffer(t *testing.T) {
	r9(t, ResponseReceived, "Your application",
		"Thank you for applying. Fraud notice: we do not ask candidates for money or payment when we make a job offer.")
	r9(t, ResponseReceived, "Başvurunuz",
		"Başvurunuz için teşekkür ederiz. Dolandırıcılık girişimlerine karşı: iş teklifi için hiçbir ücret talep edilmez.")
}

func TestBughuntR9AConditionalInviteDropped(t *testing.T) {
	r9(t, ResponseInterview, "Your application",
		"We were impressed by your application. If you are still interested, we will schedule an interview with you next week. Please reply with your availability.",
		"Congratulations, you passed the test! If you are available next week, we will schedule an interview with you.")
	r9(t, ResponseInterview, "Başvurunuz hakkında",
		"Başvurunuz olumlu değerlendirildi. Müsait olduğunuz zamanı bildirmeniz halinde mülakat planlayacağız.",
		"Bir sonraki aşamaya geçtiniz. Uygunluk durumunuzu iletmeniz halinde sizinle bir mülakat planlayacağız.")
}

func TestBughuntR9AConditionalOfferDropped(t *testing.T) {
	r9(t, ResponseOffer, "Your application",
		"Congratulations! If you accept our job offer, we will contact you to sign the contract.")
	r9(t, ResponseOffer, "Başvurunuz hakkında",
		"Tebrikler! Teklifimizi kabul etmeniz durumunda 2 Ocak'ta işe başlayacaksınız.")
}

func TestBughuntR9ADeclinedPerkReadAsRejection(t *testing.T) {
	r9(t, ResponseInterview, "Your application",
		"We would like to invite you to an interview. Please note that we do not offer you parking at the office.")
	r9(t, ResponseOffer, "Your application",
		"We are pleased to offer you the position. Please note that we do not offer you relocation support.")
}

func TestBughuntR9ADeclineMissed(t *testing.T) {
	r9(t, ResponseRejected, "Your application",
		"I'm afraid we won't be able to extend this offer to you.")
}

func TestBughuntR9ATurkishAckReadAsInterview(t *testing.T) {
	r9(t, ResponseReceived, "Başvurunuz",
		"Başvurunuz için teşekkür ederiz. Başvurunuzun ilgili pozisyon için uygun olması halinde mülakata davet edilirsiniz.")
}
