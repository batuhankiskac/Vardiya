package emailimport

import "testing"

func bhKind(subject, body string) string {
	r, ok := ClassifyResponse(Message{From: "hr@acme.example.com", Subject: subject, Text: body})
	if !ok {
		return "none"
	}
	return string(r.Kind)
}

func bhCheck(t *testing.T, subject, body, want string) {
	t.Helper()
	if got := bhKind(subject, body); got != want {
		t.Errorf("%q: got %s, want %s", body, got, want)
	}
}

func TestBughuntEM1(t *testing.T) { // negated offer
	bhCheck(t, "Your application", "Thank you for your time. We have decided not to extend you a job offer.", "rejected")
	bhCheck(t, "Your application", "After the interview, we are not able to make you a job offer.", "rejected")
}

func TestBughuntEM2(t *testing.T) { // negated / conditional interview
	bhCheck(t, "Your application", "We will not be inviting you to an interview for this position.", "rejected")
	bhCheck(t, "Your application", "Thank you for applying. Only shortlisted candidates will be invited to an interview.", "received")
}

func TestBughuntEM3(t *testing.T) { // fraud-warning footer
	bhCheck(t, "Acme", "Thank you for applying. Beware of scams: Acme never asks for payment as part of a job offer.", "received")
}

func TestBughuntEM4(t *testing.T) { // quoted text of the candidate's own mail
	bhCheck(t, "Re: Interview for your application",
		"No problem, how about Wednesday?\n\nOn Mon, 2 Mar 2026, Ada Example <ada@example.com> wrote:\n> Unfortunately I cannot make Tuesday for the interview.\n", "none")
}

func TestBughuntEM5(t *testing.T) { // cancel boilerplate inside an invite
	bhCheck(t, "Interview invitation", "We would like to invite you to an interview for the Engineer position. If you need to cancel or reschedule, reply to this e-mail.", "interview")
}

func TestBughuntEM6(t *testing.T) { // footer "update" suppresses an outcome
	bhCheck(t, "Interview invitation", "We would like to invite you to an interview for the Engineer position.\n\nUpdate your notification preferences here.", "interview")
}

func TestBughuntEM7(t *testing.T) { // Turkish subject "is ilani" treated as a digest
	bhCheck(t, "Muhasebe Uzmanı iş ilanı başvurunuz hakkında", "Maalesef başvurunuz olumsuz sonuçlanmıştır.", "rejected")
}

func TestBughuntEM8(t *testing.T) { // encoded display name with a comma
	m, _ := ParseMessage([]byte("From: =?utf-8?q?Acme=2C_Inc=2E?= <no-reply@greenhouse.io>\r\nSubject: x\r\n\r\nbody\r\n"))
	if m.FromName != "Acme, Inc." {
		t.Errorf("FromName = %q", m.FromName)
	}
}

func TestBughuntEM9(t *testing.T) { // byte offsets taken from the lower-cased copy
	if got := cleanTitle("İş Geliştirme - Satış"); got != "İş Geliştirme" {
		t.Errorf("title = %q", got)
	}
}

func TestBughuntEM9Panic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic: %v", r)
		}
	}()
	cleanTitle("ȺȺȺȺȺȺ at x")
}

func TestBughuntEM9Classify(t *testing.T) { // same panic reached from a received e-mail
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic: %v", r)
		}
	}()
	bhKind("Application: ȺȺȺȺȺȺ at x", "Unfortunately we will not proceed with your application.")
}
