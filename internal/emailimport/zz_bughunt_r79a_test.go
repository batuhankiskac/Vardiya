package emailimport

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// r79Refusing refuses the bodies of several mails and may cut the line once, at the body of cut asked for alone.
type r79Refusing struct {
	imapserver.Session
	conn net.Conn
	bad  []imap.UID
	cut  imap.UID
	done *atomic.Bool
}

func (s *r79Refusing) Fetch(w *imapserver.FetchWriter, set imap.NumSet, o *imap.FetchOptions) error {
	if u, ok := set.(imap.UIDSet); ok && len(o.BodySection) > 0 {
		if n, _ := u.Nums(); len(n) == 1 && n[0] == s.cut && s.done.CompareAndSwap(false, true) {
			s.conn.Close()
			return nil
		}
		if slices.ContainsFunc(s.bad, u.Contains) {
			return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "could not be converted"}
		}
	}
	return s.Session.Fetch(w, set, o)
}

// Every other mail is read once and only once, over as many checks as it takes, and the last check works.
func TestR79ARefusedMails(t *testing.T) {
	for _, c := range []struct {
		name   string
		n      int
		bad    []imap.UID
		cut    imap.UID
		large  int // number of a mail over the size limit
		sender bool
	}{
		{"three in several batches, one at the cap", 130, []imap.UID{5, 45, 100}, 0, 0, false},
		{"the cap between two", 130, []imap.UID{100, 101}, 0, 0, false},
		{"line cut in the reading one by one", 30, []imap.UID{12}, 15, 0, false},
		{"line cut at the refused one's batch start", 30, []imap.UID{12}, 11, 0, false},
		{"a large one beside it", 12, []imap.UID{3}, 0, 5, false},
		{"alerts only", 25, []imap.UID{3, 9}, 0, 0, true},
		{"the last but one", 12, []imap.UID{11}, 0, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			mem, user := imapmemserver.New(), imapmemserver.NewUser("ben@example.com", "app-sifre")
			if err := user.Create("INBOX", nil); err != nil {
				t.Fatal(err)
			}
			mem.AddUser(user)
			var done atomic.Bool
			srv := imapserver.New(&imapserver.Options{NewSession: func(co *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
				return &r79Refusing{mem.NewSession(), co.NetConn(), c.bad, c.cut, &done}, nil, nil
			}, InsecureAuth: true})
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			go srv.Serve(ln)
			defer srv.Close()
			from, fetch := "HR <hr@acme.com>", FetchResponses
			if c.sender {
				from, fetch = "LinkedIn <jobs@linkedin.com>", FetchNew
			}
			for i := 1; i <= c.n; i++ {
				text := "text"
				if i == c.large {
					text = strings.Repeat("long line of text\r\n", maxMessageBytes/15)
				}
				appendMsg(t, user, msg(from, fmt.Sprintf("Mail %03d.", i), text))
			}
			cfg := IMAPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: SecurityNone, Username: "ben@example.com"}
			var st IMAPState
			seen := map[string]int{}
			var last error
			for range 5 {
				res, err := fetch(context.Background(), cfg, "app-sifre", st)
				if last = err; err != nil {
					continue
				}
				st = res.State
				for _, m := range res.Messages {
					p, _ := ParseMessage(m)
					seen[p.Subject]++
				}
			}
			if last != nil {
				t.Errorf("the last check fails: %v", last)
			}
			for i := 1; i <= c.n; i++ {
				want := 1
				if slices.Contains(c.bad, imap.UID(i)) {
					want = 0
				}
				if s := fmt.Sprintf("Mail %03d.", i); seen[s] != want {
					t.Errorf("%s read %d times, want %d", s, seen[s], want)
				}
			}
		})
	}
}
