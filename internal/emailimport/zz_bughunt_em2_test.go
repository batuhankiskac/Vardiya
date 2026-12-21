package emailimport

import "testing"

// Table around EM-1..EM-7: the boilerplate, negation and quote rules must not
// hide real outcomes either.
func TestBughuntEMOutcomes(t *testing.T) {
	const quoteTR = "\n\n2 Mar 2026 Pzt, 10:15 tarihinde Ada Örnek <ada@example.com> şunu yazdı:\n> Maalesef salı günü mülakata gelemiyorum.\n"
	cases := []struct{ subject, body, want string }{
		{"Başvurunuz", "Size şu aşamada iş teklifi sunamıyoruz.", "rejected"},
		{"Başvurunuz", "Sizi bu pozisyon için mülakata davet edemiyoruz.", "rejected"},
		{"Update on your application", "We would like to invite you to an interview for the Analyst position.", "interview"},
		{"Update on your application", "Unfortunately we have filled the position.", "rejected"},
		{"Başvurunuz hakkında", "Sizi mülakata davet etmek istiyoruz. İptal etmek isterseniz bu e-postayı yanıtlayın.", "interview"},
		{"Başvurunuz", "Başvurunuz için teşekkür ederiz. Uygun bulunmanız halinde mülakata davet edileceksiniz.", "received"},
		{"Your application", "Thank you for applying. If you are selected, we will invite you to an interview.", "received"},
		{"Re: Mülakat", "Çarşamba uygun mu?" + quoteTR, "none"},
		{"Offer", "We are pleased to offer you the Analyst position. Please do not hesitate to contact us.", "offer"},
		{"Offer", "Congratulations! We would like to make you a job offer.\nIf you have questions, call us.", "offer"},
		{"Interview", "If you are available on Monday, we would like to invite you to an interview.", "interview"},
		{"Interview", "We would like to invite you\nto an interview on Monday.", "interview"},
		{"Fwd: result", "---------- Forwarded message ---------\nFrom: HR\n\nUnfortunately we will not proceed with your application.", "rejected"},
		{"Interview", "Your interview has been cancelled.", "none"},
		{"Interview", "We have updated the time of your interview. We invite you to confirm.", "none"},
	}
	for _, c := range cases {
		if got := bhKind(c.subject, c.body); got != c.want {
			t.Errorf("%q / %q: got %s, want %s", c.subject, c.body, got, c.want)
		}
	}
}

// EM-4 for HTML-only replies.
func TestBughuntEM4HTML(t *testing.T) {
	m := Message{From: "hr@acme.example.com", Subject: "Re: Interview",
		HTML: `<p>No problem, how about Wednesday?</p><blockquote><p>Unfortunately I cannot make the interview.</p></blockquote>`}
	if r, ok := ClassifyResponse(m); ok {
		t.Errorf("quoted text classified: %+v", r)
	}
}
