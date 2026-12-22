package emailimport

import (
	"strings"
	"testing"
)

const r24Head = "From: Ali Veli <ali@example.com>\nSent: Monday, 7 December 2026 10:00\nTo: HR <hr@acme.com>\nSubject: Application\n\n"

// EM-86: Outlook marks the earlier message only by its head.
func TestBughuntR24OutlookHistory(t *testing.T) {
	invite := "We would like to invite you to an interview for the Backend Engineer position.\n"
	html := `<div><p>Hi Ali,</p><p>Noted, thank you.</p></div><div><p><b>From:</b> Ali Veli &lt;ali@example.com&gt;<br><b>Sent:</b> Monday, 7 December 2026 10:00<br><b>To:</b> HR<br><b>Subject:</b> Application</p></div><p>` + invite + `</p>`
	tr := "Merhaba,\n\nBilginiz için teşekkürler.\n\nKimden: Ali Veli <ali@example.com>\nGönderildi: 7 Aralık 2026 Pazartesi 10:00\nKime: İK\nKonu: Başvuru\n\nSizi mülakata davet ediyoruz.\n"
	for _, c := range []struct {
		want string
		m    Message
	}{
		{"none", Message{Subject: "RE: Application", Text: "Hi Ali,\n\nNoted, thank you.\n\n________________________________\n" + r24Head + invite}},
		{"none", Message{Subject: "RE: Application", HTML: html}},
		{"none", Message{Subject: "YNT: Başvuru", Text: tr}},
		// The answer above the history still counts.
		{"rejected", Message{Subject: "RE: Application", Text: "Hi Ali,\n\nUnfortunately we will not be moving forward with your application.\n\n" + r24Head + invite}},
		// A forwarded message is the news itself.
		{"interview", Message{Subject: "FW: Application", Text: "See below.\n\n" + r24Head + invite}},
		{"interview", Message{Subject: "Application", Text: "---------- Forwarded message ---------\n" + r24Head + invite}},
		{"interview", Message{Subject: "Application", Text: "________________________________\n" + r24Head + invite}},
		// Times of a meeting are no head.
		{"interview", Message{Subject: "Interview", Text: "Details\nFrom: 10:00\nTo: 11:00\nDate: 5 May\n" + invite}},
	} {
		r, ok := ClassifyResponse(c.m)
		got := string(r.Kind)
		if !ok {
			got = "none"
		}
		if got != c.want {
			t.Errorf("got %s, want %s: %q", got, c.want, c.m.Subject+c.m.Text+c.m.HTML)
		}
	}
}

// EM-87: a text part that only points to the HTML part.
func TestBughuntR24StubText(t *testing.T) {
	mail := func(text, html string) Message {
		m, _ := ParseMessage([]byte("From: HR <hr@acme.com>\nSubject: Your application\nContent-Type: multipart/alternative; boundary=b\n\n--b\nContent-Type: text/plain\n\n" + text +
			"\n--b\nContent-Type: text/html\n\n<p>" + html + "</p>\n--b--\n"))
		return m
	}
	no := "We regret to inform you that we will not be moving forward with your application."
	if r, _ := ClassifyResponse(mail("Please view this email in an HTML capable client.", no)); r.Kind != ResponseRejected {
		t.Errorf("rejection in the HTML part not seen: %q", r.Kind)
	}
	if got := messageBody(mail(no, no+"</p><p>Acme Ltd, Example Street 1")); strings.TrimSpace(got) != no {
		t.Errorf("a real text part was left out: %q", got)
	}
}

// EM-88, EM-89: parts that were shown raw, or cut at the first stray byte.
func TestBughuntR24LenientParts(t *testing.T) {
	m, _ := ParseMessage([]byte("From: HR <hr@acme.com>\nSubject: Hi\nContent-Type: multipart/alternative; boundary=----=_Part_12_345.678\n\n------=_Part_12_345.678\nContent-Type: text/plain; charset=utf-8\n\nHello Ali\n------=_Part_12_345.678--\n"))
	if strings.TrimSpace(m.Text) != "Hello Ali" {
		t.Errorf("unquoted boundary: %q", m.Text)
	}
	m, _ = ParseMessage([]byte("From: a@b.com\nContent-Type: text/plain; charset=utf-8\nContent-Transfer-Encoding: quoted-printable\n\nThank you.\x0c\nBa=C5=9Fvuru so=\nft 100=25.\n"))
	if !strings.Contains(m.Text, "Başvuru soft 100%.") {
		t.Errorf("quoted-printable with a stray byte: %q", m.Text)
	}
}

func TestBughuntR24Glassdoor(t *testing.T) {
	for u, want := range map[string]bool{
		"https://glassdoor.xyz.io/job-listing/j?jl=1234567":     false,
		"https://www.glassdoor.com/job-listing/j?jl=1234567":    true,
		"https://www.glassdoor.co.uk/job-listing/j?jl=1234567":  true,
		"https://www.glassdoor.com.au/job-listing/j?jl=1234567": true,
		"https://www.glassdoor.de/job-listing/j?jl=1234567":     true,
	} {
		if _, ok := Classify(u); ok != want {
			t.Errorf("%s: %v", u, ok)
		}
	}
}
