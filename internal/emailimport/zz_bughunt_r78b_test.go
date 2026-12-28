package emailimport

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// refusing answers NO to the body of one message, as Exchange does for a mail it cannot
// convert ("The requested message could not be converted to an RFC-822 compatible format").
type refusing struct {
	imapserver.Session
	bad imap.UID
}

func (s *refusing) Fetch(w *imapserver.FetchWriter, set imap.NumSet, o *imap.FetchOptions) error {
	if u, ok := set.(imap.UIDSet); ok && s.bad != 0 && len(o.BodySection) > 0 && u.Contains(s.bad) {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "The requested message could not be converted to an RFC-822 compatible format."}
	}
	return s.Session.Fetch(w, set, o)
}

func startRefusing(t *testing.T, bad imap.UID) (*imapmemserver.User, int) {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("ben@example.com", "app-sifre")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return &refusing{mem.NewSession(), bad}, nil, nil
	}, InsecureAuth: true})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return user, ln.Addr().(*net.TCPAddr).Port
}

// One mail the server cannot give out must not keep the ones after it from being read, now
// and at every later check.
func TestR78BOneUnreadableMail(t *testing.T) {
	for _, c := range []struct {
		name string
		n    int
		bad  imap.UID
	}{
		{"control: none is refused", 5, 0},
		{"the first of five", 5, 1},
		{"in the middle of five", 5, 3},
		{"the newest", 5, 5},
		{"in the second batch", 15, 12},
	} {
		t.Run(c.name, func(t *testing.T) {
			user, port := startRefusing(t, c.bad)
			for i := 1; i <= c.n; i++ {
				appendMsg(t, user, msg("HR <hr@acme.com>", fmt.Sprintf("Mail %02d.", i), "text"))
			}
			cfg := IMAPConfig{Host: "127.0.0.1", Port: port, Security: SecurityNone, Username: "ben@example.com"}
			var st IMAPState
			seen := map[string]bool{}
			var last error
			for range 4 { // four checks
				res, err := FetchResponses(context.Background(), cfg, "app-sifre", st)
				if last = err; err != nil {
					continue
				}
				st = res.State
				for _, m := range res.Messages {
					p, _ := ParseMessage(m)
					seen[p.Subject] = true
				}
			}
			for i := 1; i <= c.n; i++ {
				if s := fmt.Sprintf("Mail %02d.", i); imap.UID(i) != c.bad && !seen[s] {
					t.Errorf("%s never read (last error: %v)", s, last)
				}
			}
		})
	}
}

// busy answers NO to every body, as a server under load does.
type busy struct {
	imapserver.Session
	on *atomic.Bool
}

func (s *busy) Fetch(w *imapserver.FetchWriter, set imap.NumSet, o *imap.FetchOptions) error {
	if len(o.BodySection) > 0 && s.on.Load() {
		return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "Server busy"}
	}
	return s.Session.Fetch(w, set, o)
}

// A server that refuses everything for a while must not make the mails count as read.
func TestR78BusyServerSkipsNothing(t *testing.T) {
	mem, user := imapmemserver.New(), imapmemserver.NewUser("ben@example.com", "app-sifre")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(user)
	var on atomic.Bool
	on.Store(true)
	srv := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return &busy{mem.NewSession(), &on}, nil, nil
	}, InsecureAuth: true})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	for i := range 25 {
		appendMsg(t, user, msg("HR <hr@acme.com>", fmt.Sprintf("Mail %02d.", i), "text"))
	}
	cfg := IMAPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: SecurityNone, Username: "ben@example.com"}
	res, err := FetchResponses(context.Background(), cfg, "app-sifre", IMAPState{})
	if err == nil || res.State.LastUID != 0 {
		t.Fatalf("busy server: error %v, last %d", err, res.State.LastUID)
	}
	on.Store(false)
	if res, err = FetchResponses(context.Background(), cfg, "app-sifre", res.State); err != nil || len(res.Messages) != 25 {
		t.Fatalf("%d messages, %v", len(res.Messages), err)
	}
}
