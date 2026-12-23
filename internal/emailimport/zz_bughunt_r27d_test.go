package emailimport

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// New mails of many professions, each with the outcome a careful reader gives.
// Most of the "none" lines moved a job before: a practical "unfortunately", an
// offer of somebody else, a letter to a customer.
func TestBughuntR27DMails(t *testing.T) {
	b, err := os.ReadFile("testdata/responses_r27.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		p := strings.SplitN(line, "|", 3)
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: p[1], Text: strings.ReplaceAll(p[2], `\n`, "\n")})
		got := string(r.Kind)
		if !ok {
			got = "none"
		}
		if got != p[0] {
			t.Errorf("got %s, want %s: %s | %s", got, p[0], p[1], p[2])
		}
	}
}

// Words of a customer letter that a real answer may use too.
func TestBughuntR27DStillRejected(t *testing.T) {
	for _, text := range []string{
		"Your application to the police has been unsuccessful. We wish you well.",
		"Your application has been unsuccessful. Please quote reference 4471 if you write to us.",
		"Kredi uzmanı pozisyonu için başvurunuz olumsuz sonuçlanmıştır.",
		"Your application for the Loan Officer role has been rejected.",
	} {
		if r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application", Text: text}); !ok || r.Kind != ResponseRejected {
			t.Errorf("got %q, want rejected: %s", r.Kind, text)
		}
	}
}

// A company named in the text is the employer only as the place of the job.
func TestBughuntR27DCompanyInText(t *testing.T) {
	for _, c := range []struct {
		text, name string
		want       bool
	}{
		{"We would like to invite you to an interview at Leeds on Monday.", "Leeds", false},
		{"We were impressed by your time at Initech and would like to invite you to an interview.", "Initech", false},
		{"You worked in a similar role at Initech, so we would like to invite you to an interview.", "Initech", false},
		{"merhaba, Initech firmasında edindiğiniz deneyim bizi etkiledi. Sizi mülakata davet ediyoruz.", "Initech", false},
		{"We would like to invite you to an interview for the Clerk position at Initech.", "Initech", true},
		{"We would like to invite you to an interview with Initech.", "Initech", true},
		{"merhaba, Initech firmasında açık olan kasiyer pozisyonu için sizi mülakata davet ediyoruz.", "Initech", true},
		{"merhaba, Initech ekibimiz sizi mülakata davet ediyor.", "Initech", true},
	} {
		m := Message{From: "hr@globex.com", FromName: "Globex HR", Subject: "Interview", Text: c.text}
		_, hints := companyHints(m, m.Subject+"\n"+m.Text)
		if got := slices.Contains(hints, c.name); got != c.want {
			t.Errorf("hint %v, want %v: %s (%v)", got, c.want, c.text, hints)
		}
		// Without a mail domain of its own the text is all there is.
		for _, from := range []string{"someone@gmail.com", "notify@myworkday.com"} {
			m.From, m.FromName = from, ""
			if _, hints := companyHints(m, m.Subject+"\n"+m.Text); !slices.Contains(hints, c.name) {
				t.Errorf("%s: no hint %s: %s (%v)", from, c.name, c.text, hints)
			}
		}
	}
}
