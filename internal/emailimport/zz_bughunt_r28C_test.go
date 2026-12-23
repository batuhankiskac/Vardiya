package emailimport

import "testing"

// Buttons are written with a capital: "İ" is no case variant of "i" for a
// regexp, so the button became the title of the job.
func TestBughuntR28CTurkishButtonIsNoTitle(t *testing.T) {
	for _, b := range []string{"İlanı İncele", "İlana Git", "İncele", "İLANI GÖRÜNTÜLE", "HIZLI BAŞVUR", "BAŞVUR", "VIEW JOB", "ilanı incele"} {
		m := Message{HTML: `<table><tr><td>Muhasebe Uzmanı</td></tr><tr><td>Örnek Gıda</td></tr><tr><td>İzmir</td></tr>
			<tr><td><a href="https://www.kariyer.net/is-ilani/ornek-gida-muhasebe-uzmani-3912345">` + b + `</a></td></tr></table>`}
		c := Extract([]Message{m})
		if len(c) != 1 || c[0].Title != "Muhasebe Uzmanı" || c[0].Company != "Örnek Gıda" || c[0].Location != "İzmir" {
			t.Errorf("%q: %+v", b, c)
		}
	}
	for _, title := range []string{"İnceleme Uzmanı", "İlan Editörü", "İK Uzmanı", "IT Support", "INTERN", "Yeni Mezun Mühendis"} {
		if isNoise(title) {
			t.Errorf("title %q taken for a button", title)
		}
	}
}

// One bad parameter (a file name with a space and no quotes) made any part
// text/plain: markup and the bytes of a PDF became the text of the mail.
func TestBughuntR28CBadContentTypeParameter(t *testing.T) {
	parse := func(ctype, body string) Message {
		t.Helper()
		m, err := ParseMessage([]byte("From: hr@acme.example\r\nSubject: Teklif\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" +
			"--b\r\nContent-Type: " + ctype + "\r\n\r\n" + body + "\r\n--b--\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	for _, ct := range []string{"text/html; charset=windows-1254; name=is ilani.html", `Text/HTML; name=is ilani.html; charset="windows-1254"`, "text/html; charset=windows-1254 format=flowed"} {
		if m := parse(ct, "<p>\xddlan \xb11</p>"); m.Text != "" || m.HTML != "<p>İlan ±1</p>\n" {
			t.Errorf("%s: text %q, html %q", ct, m.Text, m.HTML)
		}
	}
	if m := parse("application/pdf; name=Teklif Mektubu.pdf", "%PDF-1.7"); m.Text != "" || m.HTML != "" {
		t.Errorf("attachment read as text: %q %q", m.Text, m.HTML)
	}
	for _, ct := range []string{"text/plain; name=not defteri.txt", "text/plain", ""} {
		if m := parse(ct, "Merhaba"); m.Text != "Merhaba\n" {
			t.Errorf("%q: text %q", ct, m.Text)
		}
	}
}
