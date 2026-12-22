package emailimport

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

// FetchResult.Messages are "oldest first"; large mails come after all others.
func TestBughuntR18ALargeMailOrder(t *testing.T) {
	user, port := startServer(t)
	appendMsg(t, user, msg("HR <hr@acme.com>", "FIRST", strings.Repeat(strings.Repeat("x", 76)+"\r\n", 4<<20/78)))
	appendMsg(t, user, msg("HR <hr@acme.com>", "SECOND", "x"))
	cfg := IMAPConfig{Host: "127.0.0.1", Port: port, Security: SecurityNone, Username: "ben@example.com"}
	res, err := FetchResponses(context.Background(), cfg, "app-sifre", IMAPState{})
	if err != nil || len(res.Messages) != 2 {
		t.Fatal(len(res.Messages), err)
	}
	if p, _ := ParseMessage(res.Messages[0]); p.Subject != "FIRST" {
		t.Errorf("first message is %q", p.Subject)
	}
}

func TestBughuntR18ATruncated(t *testing.T) {
	big := strings.Repeat("A", 4<<20)
	html := "<p>We are pleased to offer you the position of Accountant at Acme.</p>"
	hd := "From: HR <hr@acme.com>\r\nSubject: Your application\r\nMIME-Version: 1.0\r\n"
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	for name, raw := range map[string]string{
		"base64 html, inline image data": hd + "Content-Type: text/html\r\nContent-Transfer-Encoding: base64\r\n\r\n" + b64(html+"<img src='data:"+big+"'>"),
		"qp html":                        hd + "Content-Type: text/html\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" + html + strings.Repeat(strings.Repeat("A", 75)+"=\r\n", 50000),
		"mixed>related":                  hd + "Content-Type: multipart/mixed; boundary=a\r\n\r\n--a\r\nContent-Type: multipart/related; boundary=b\r\n\r\n--b\r\nContent-Type: text/html\r\n\r\n" + html + "\r\n--b\r\nContent-Type: image/png\r\nContent-Transfer-Encoding: base64\r\n\r\n" + big + "\r\n--b--\r\n--a--\r\n",
		"plain":                          hd + "Content-Type: text/plain\r\n\r\nWe are pleased to offer you the position of Accountant at Acme.\r\n" + big,
	} {
		m, err := ParseMessage([]byte(raw[:largeHeadBytes]))
		r, ok := ClassifyResponse(m)
		if err != nil || !ok || r.Kind != ResponseOffer {
			t.Errorf("%s: %v %v %v", name, err, ok, r.Kind)
		}
	}
}
