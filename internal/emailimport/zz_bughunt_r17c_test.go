package emailimport

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// r17cSession appends mails between the sender searches of one check.
type r17cSession struct {
	imapserver.Session
	n    *int
	hook func(n int)
}

func (s *r17cSession) Search(k imapserver.NumKind, c *imap.SearchCriteria, o *imap.SearchOptions) (*imap.SearchData, error) {
	d, err := s.Session.Search(k, c, o)
	*s.n++
	s.hook(*s.n)
	return d, err
}

// Two alerts arrive during a check, the first from a sender that was already
// searched. The marker jumps to the second one; the first is never read.
func TestBughuntR17CAlertDuringCheckIsLost(t *testing.T) {
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("ben@example.com", "pw")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(user)
	n := 0
	srv := imapserver.New(&imapserver.Options{InsecureAuth: true, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return &r17cSession{mem.NewSession(), &n, func(n int) {
			if n == 1 {
				appendMsg(t, user, msg("LinkedIn <a@linkedin.com>", "FIRST", "x"))
				appendMsg(t, user, msg("Indeed <a@indeed.com>", "SECOND", "x"))
			}
		}}, nil, nil
	}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	defer srv.Close()
	cfg := IMAPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: SecurityNone, Username: "ben@example.com",
		Senders: []string{"linkedin.com", "indeed.com"}}
	all, st := "", IMAPState{}
	for range 3 {
		res, err := FetchNew(context.Background(), cfg, "pw", st)
		if err != nil {
			t.Fatal(err)
		}
		st = res.State
		for _, m := range res.Messages {
			all += string(m)
		}
	}
	if !strings.Contains(all, "SECOND") || !strings.Contains(all, "FIRST") {
		t.Errorf("after three checks, FIRST read: %v, SECOND read: %v", strings.Contains(all, "FIRST"), strings.Contains(all, "SECOND"))
	}
}

// Passing check: 250 mails are read exactly once over three checks, a new
// UIDVALIDITY starts over.
func TestBughuntR17CLargeMailbox(t *testing.T) {
	user, port := startServer(t)
	for i := range 250 {
		appendMsg(t, user, msg("HR <hr@acme.com>", fmt.Sprintf("S%03d", i), "x"))
	}
	cfg := IMAPConfig{Host: "127.0.0.1", Port: port, Security: SecurityNone, Username: "ben@example.com"}
	seen := map[string]int{}
	st := IMAPState{}
	for range 4 {
		res, err := FetchResponses(context.Background(), cfg, "app-sifre", st)
		if err != nil {
			t.Fatal(err)
		}
		st = res.State
		for _, m := range res.Messages {
			p, _ := ParseMessage(m)
			seen[p.Subject]++
		}
	}
	if len(seen) != 250 {
		t.Errorf("read %d", len(seen))
	}
	for s, n := range seen {
		if n != 1 {
			t.Errorf("%s read %d times", s, n)
		}
	}
	st.UIDValidity += 7
	if res, err := FetchResponses(context.Background(), cfg, "app-sifre", st); err != nil || len(res.Messages) != 100 || !res.More {
		t.Errorf("new uidvalidity: %d %v", len(res.Messages), err)
	}
}

// Passing check: the connection dies inside a message body.
func TestBughuntR17CConnectionLostMidFetch(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		fmt.Fprint(c, "* OK [CAPABILITY IMAP4rev1] ready\r\n")
		r := bufio.NewReader(c)
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				return
			}
			tag, rest, _ := strings.Cut(strings.TrimSpace(l), " ")
			switch {
			case strings.HasPrefix(rest, "CAPABILITY"):
				fmt.Fprint(c, "* CAPABILITY IMAP4rev1\r\n")
			case strings.HasPrefix(rest, "EXAMINE"):
				fmt.Fprint(c, "* 2 EXISTS\r\n* OK [UIDVALIDITY 5] x\r\n* OK [UIDNEXT 3] x\r\n")
			case strings.HasPrefix(rest, "UID SEARCH"):
				fmt.Fprint(c, "* SEARCH 1 2\r\n")
			case strings.Contains(rest, "RFC822.SIZE"):
				fmt.Fprint(c, "* 1 FETCH (UID 1 RFC822.SIZE 20)\r\n* 2 FETCH (UID 2 RFC822.SIZE 2000)\r\n")
			case strings.HasPrefix(rest, "UID FETCH"):
				fmt.Fprint(c, "* 1 FETCH (UID 1 BODY[] {12}\r\nSubject: a\r\n)\r\n* 2 FETCH (UID 2 BODY[] {2000}\r\nSubject: b")
				return
			}
			fmt.Fprintf(c, "%s OK done\r\n", tag)
		}
	}()
	cfg := IMAPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: SecurityNone, Username: "ben"}
	res, err := FetchResponses(context.Background(), cfg, "pw", IMAPState{})
	if err == nil {
		t.Errorf("no error; state %+v, %d messages", res.State, len(res.Messages))
	}
}
