package emailimport

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
)

// A base64 body with padding in the middle was cut there: chunks encoded one by
// one, or a footer that a mail gateway put below the body.
func TestBughuntBase64PaddingInside(t *testing.T) {
	enc := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	for name, c := range map[string]struct{ body, want string }{
		"one piece (control)":          {enc("Merhaba, sizi mülakata davet ediyoruz."), "Merhaba, sizi mülakata davet ediyoruz."},
		"chunks without pad (control)": {enc("Merhaba, sizi")[:16] + "\r\n" + enc("Merhaba, sizi")[16:], "Merhaba, sizi"},
		"chunks with padding":          {enc("Merhaba, sizi ") + "\r\n" + enc("mülakata davet ediyoruz."), "Merhaba, sizi mülakata davet ediyoruz."},
		"footer of a gateway":          {enc("Görüşme saati 14:30") + "\r\n\r\n-- \r\nScanned", "Görüşme saati 14:30"},
	} {
		m, err := ParseMessage([]byte("From: HR <hr@acme.com>\r\nSubject: Hi\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" + c.body + "\r\n"))
		if err != nil || !strings.HasPrefix(m.Text, c.want) {
			t.Errorf("%s: %q, want %q", name, m.Text, c.want)
		}
	}
}

// One header line without a colon made the whole mail, headers and undecoded
// body, the text of a mail from nobody; in a part it dropped all parts.
func TestBughuntStrayHeaderLine(t *testing.T) {
	const from = "From: HR <hr@acme.com>\r\nSubject: Your application\r\n"
	const body = "\r\nTWVyaGFiYQ==\r\n" // Merhaba
	const typ = "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n"
	for name, raw := range map[string]string{
		"control":             from + typ + body,
		"folded (control)":    from + "X-Spam-Report: ok\r\n and more\r\n" + typ + body,
		"wrapped, no indent":  from + "X-Spam-Report: ok\r\nand more\r\n" + typ + body,
		"in a part (control)": from + "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\n" + typ + body + "--b--\r\n",
		"in a part":           from + "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nX-Note: a\r\nand more\r\n" + typ + body + "--b--\r\n",
	} {
		m, err := ParseMessage([]byte(raw))
		if err != nil || m.From != "hr@acme.com" || strings.TrimSpace(m.Text) != "Merhaba" {
			t.Errorf("%s: from %q, text %q", name, m.From, m.Text)
		}
	}
}

// cutProxy forwards to port and closes every connection after max bytes from the
// server: what the time limit of a check does on a slow line.
func cutProxy(t *testing.T, port int, max int64) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				s, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
				if err != nil {
					return
				}
				defer s.Close()
				go io.Copy(s, c)
				io.CopyN(c, s, max)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// The mails of a check are read in one piece and dropped together: when they do
// not fit into the time limit, every later check starts over and none is read.
func TestBughuntCutCheckMakesProgress(t *testing.T) {
	user, port := startServer(t)
	const mails = 40
	for i := range mails {
		appendMsg(t, user, msg("HR <hr@acme.com>", fmt.Sprintf("M%d", i), strings.Repeat(strings.Repeat("x", 70)+"\r\n", 3500))) // 250 KB
	}
	for name, max := range map[string]int64{"fast line (control)": 1 << 30, "slow line": 4 << 20} {
		cfg := IMAPConfig{Host: "127.0.0.1", Port: cutProxy(t, port, max), Security: SecurityNone, Username: "ben@example.com"}
		st, read := IMAPState{}, 0
		var last error
		for range 8 { // the hourly checks; the caller saves the state only without an error
			res, err := FetchResponses(context.Background(), cfg, "app-sifre", st)
			if last = err; err == nil {
				st, read = res.State, read+len(res.Messages)
			}
		}
		if read != mails {
			t.Errorf("%s: %d of %d mails read after 8 checks, last error: %v", name, read, mails, last)
		}
	}
}
