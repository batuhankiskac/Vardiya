package emailimport

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

func msg(from, subject, body string) []byte {
	return []byte("From: " + from + "\r\nSubject: " + subject + "\r\nDate: " + time.Now().Format(time.RFC1123Z) +
		"\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body + "\r\n")
}

// startServer runs the in-memory IMAP server on loopback and returns the
// user (to append messages) and the port.
func startServer(t *testing.T) (*imapmemserver.User, int) {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("ben@example.com", "app-sifre")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		InsecureAuth: true,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return user, ln.Addr().(*net.TCPAddr).Port
}

func appendMsg(t *testing.T, u *imapmemserver.User, raw []byte) {
	t.Helper()
	if _, err := u.Append("INBOX", &literal{strings.NewReader(string(raw)), int64(len(raw))}, &imap.AppendOptions{}); err != nil {
		t.Fatal(err)
	}
}

type literal struct {
	*strings.Reader
	n int64
}

func (l *literal) Size() int64 { return l.n }

var _ imap.LiteralReader = (*literal)(nil)

func TestFetchNewIsIncrementalAndFiltered(t *testing.T) {
	user, port := startServer(t)
	appendMsg(t, user, msg("LinkedIn <jobalerts-noreply@linkedin.com>", "A1", "Dev Intern\nAcme\nIstanbul\nhttps://www.linkedin.com/comm/jobs/view/3912345678/"))
	appendMsg(t, user, msg("Friend <friend@gmail.com>", "Hello", "not a job alert"))
	appendMsg(t, user, msg("Indeed <alert@indeed.com>", "A2", "x"))

	cfg := IMAPConfig{Host: "127.0.0.1", Port: port, Security: SecurityNone, Username: "ben@example.com"}
	ctx := context.Background()

	res, err := FetchNew(ctx, cfg, "app-sifre", IMAPState{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Messages) != 2 {
		t.Fatalf("first check: %d messages, want 2 (friend filtered out)", len(res.Messages))
	}
	if res.State.LastUID < 3 {
		t.Errorf("state not advanced: %+v", res.State)
	}
	if !strings.Contains(string(res.Messages[0]), "A1") {
		t.Errorf("order: %q", res.Messages[0])
	}
	msgs, err := ParseInput(res.Messages[0])
	if err != nil || len(Extract(msgs)) != 1 {
		t.Errorf("fetched message does not parse into a candidate: %v", err)
	}

	again, err := FetchNew(ctx, cfg, "app-sifre", res.State)
	if err != nil || len(again.Messages) != 0 {
		t.Fatalf("second check: %d messages err=%v, want none", len(again.Messages), err)
	}

	appendMsg(t, user, msg("Kariyer <bilgi@mail.kariyer.net>", "A3", "y"))
	third, err := FetchNew(ctx, cfg, "app-sifre", again.State)
	if err != nil || len(third.Messages) != 1 || !strings.Contains(string(third.Messages[0]), "A3") {
		t.Fatalf("third check: %d err=%v", len(third.Messages), err)
	}
}

func TestFetchNewBadPasswordAndConfig(t *testing.T) {
	_, port := startServer(t)
	cfg := IMAPConfig{Host: "127.0.0.1", Port: port, Security: SecurityNone, Username: "ben@example.com"}
	if _, err := FetchNew(context.Background(), cfg, "yanlis", IMAPState{}); err == nil {
		t.Error("wrong password accepted")
	}
	bad := IMAPConfig{Host: "mail.example.com", Security: SecurityNone, Username: "u"}
	if err := bad.Validate(); err == nil {
		t.Error("plain IMAP to a remote host must be refused")
	}
	if err := (&IMAPConfig{Username: "u"}).Validate(); err == nil {
		t.Error("missing host accepted")
	}
	ok := IMAPConfig{Host: "imap.gmail.com", Username: "u", Senders: []string{" a ", ""}}
	if err := ok.Validate(); err != nil || ok.Port != 993 || ok.Folder != "INBOX" || len(ok.Senders) != 1 {
		t.Errorf("defaults: %+v %v", ok, err)
	}
}
