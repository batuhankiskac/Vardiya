package emailimport

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestR47OfferSignals(t *testing.T) {
	for _, c := range [][3]string{
		{"offer", "Job offer", "We are delighted to offer you the position of Nurse."},            // control
		{"", "Offer", "Your offer letter is being drafted."},                                      // control
		{"interview", "Your application", "We are happy to offer you an interview on 5 January."}, // control
		// finding 2: the offer is made in this mail
		{"offer", "Job offer", "We are delighted to inform you that an offer is being extended to you for the Nurse position."},
		{"offer", "Job offer", "The attached offer is being made subject to references. Please sign and return it."},
		// finding 1: an interview or a test is given, the letter comes later
		{"interview", "Your application", "We are happy to offer you an interview on 5 January. The successful candidate will receive an offer letter the same week."},
		{"interview", "Your application", "We are pleased to offer you an interview on 5 January. You will receive an offer letter within a week of a successful interview."},
		{"interview", "Interview", "We are pleased to extend an invitation to interview on 5 January. After that we will share an offer letter with the successful candidate."},
		{"", "Next steps", "We are pleased to extend an invitation to an online assessment. You will receive an offer letter only later."},
		{"", "Next steps", "We are excited to make progress with your application. You will receive an offer letter once references are checked."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: c[1], Text: c[2]})
		if string(r.Kind) != c[0] {
			t.Errorf("%q is %q, want %q", c[2], r.Kind, c[0])
		}
	}
}

// finding 8
func TestR47Base64OnOneLine(t *testing.T) {
	text := "Merhaba, 5 Ocak'ta mulakata davetlisiniz. "
	b := base64.StdEncoding.EncodeToString([]byte(text))
	for name, body := range map[string]string{
		"control":                          b + "\r\n",
		"closing boundary without newline": b + "--b1--\r\n",
	} {
		m, _ := ParseMessage([]byte("From: hr@acme.com\r\nSubject: x\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b1\r\n\r\n--b1\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" + body))
		if !strings.Contains(m.Text, "mulakata") {
			t.Errorf("%s: %q", name, m.Text)
		}
	}
}
