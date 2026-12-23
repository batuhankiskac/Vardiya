package emailimport

import (
	"os"
	"strings"
	"testing"
)

func r31Kind(subject, text string) string {
	r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: subject, Text: strings.ReplaceAll(text, `\n`, "\n")})
	if !ok {
		return "none"
	}
	return string(r.Kind)
}

func TestBughuntR31AMails(t *testing.T) {
	b, err := os.ReadFile("testdata/responses_r31.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		p := strings.SplitN(line, "|", 3)
		if got := r31Kind(p[1], p[2]); got != p[0] {
			t.Errorf("got %s, want %s: %s | %s", got, p[0], p[1], p[2])
		}
	}
}

// The words that make a mail one about a job must hold "role", "vacancy" and
// "hiring" too, and "pozisyon tam zamanlı" is no full staff.
func TestBughuntR31ARoleAndVacancy(t *testing.T) {
	for _, c := range [][3]string{
		{"rejected", "Senior Accountant", "Unfortunately, your salary expectations are above our budget for this role, so we will not be able to proceed."},
		{"rejected", "Re: Electrician vacancy", "Unfortunately we have gone with someone else for this one."},
		{"rejected", "Barista", "Unfortunately we're not hiring at the moment."},
		{"rejected", "Vacancy 88213", "Unfortunately, your application for the above vacancy has been declined."},
		{"rejected", "Telephone interview", "Unfortunately, we won't be inviting you to the final stage."},
		{"rejected", "Aşçı", "Merhaba, maalesef eleman alımımız tamamlandı."},
		{"rejected", "Başvurunuz", "Firma maalesef profilinizi uygun bulmadı."},
		{"rejected", "Başvurunuz", "Maalesef kadromuz tam."},
		{"none", "Pozisyon", "Maalesef pozisyon tam zamanlı. Sizin için uygun mu?"},
		{"none", "Your question", "Unfortunately the role is only open to people who live in Germany. Do you live there?"},
		{"none", "The role in Bath", "Unfortunately the role is not fully remote."},
		{"none", "Hiring update", "Unfortunately the hiring team is short of people this week. We will reply to you on Monday."},
	} {
		if got := r31Kind(c[1], c[2]); got != c[0] {
			t.Errorf("got %s, want %s: %s | %s", got, c[0], c[1], c[2])
		}
	}
}
