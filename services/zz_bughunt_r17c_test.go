package services

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

type r17cLiteral struct{ *strings.Reader }

func (l r17cLiteral) Size() int64 { return l.Reader.Size() }

func r17cMailbox(t *testing.T) (*imapmemserver.User, emailimport.IMAPConfig) {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("ben@example.com", "pw")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{InsecureAuth: true, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return user, emailimport.IMAPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: emailimport.SecurityNone, Username: "ben@example.com"}
}

func r17cAppend(t *testing.T, u *imapmemserver.User, raw string) {
	t.Helper()
	if _, err := u.Append("INBOX", r17cLiteral{strings.NewReader(raw)}, &imap.AppendOptions{}); err != nil {
		t.Fatal(err)
	}
}

// The first check with the default senders finds nothing but moves the marker
// past the whole mailbox. The user then adds the right sender: its alerts are
// below the marker and are never read.
func TestBughuntR17CNewSenderFilterFindsNothing(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newEmailService(t)
	user, cfg := r17cMailbox(t)
	r17cAppend(t, user, "From: Alerts <alerts@jobs.example>\r\nSubject: Alert\r\nDate: "+time.Now().Format(time.RFC1123Z)+
		"\r\nContent-Type: text/plain\r\n\r\nData Intern\r\nInitech\r\nIzmir\r\nView job: https://www.linkedin.com/comm/jobs/view/3999999999/\r\n")
	if err := s.SaveIMAP(ctx, cfg, "pw", false); err != nil {
		t.Fatal(err)
	}
	if pv, err := s.CheckIMAP(ctx); err != nil || pv.Messages != 0 {
		t.Fatalf("setup: %+v %v", pv, err)
	}
	cfg.Senders = []string{"jobs.example"}
	if err := s.SaveIMAP(ctx, cfg, "", false); err != nil {
		t.Fatal(err)
	}
	pv, err := s.CheckIMAP(ctx)
	if err != nil || len(pv.Candidates) != 1 {
		t.Errorf("after adding the sender: %d messages, %d candidates, %v; want the waiting alert", pv.Messages, len(pv.Candidates), err)
	}
}

func r17cReply(attachment int) string {
	return "From: Acme HR <hr@acme.com>\r\nSubject: Job offer from Acme\r\nMessage-ID: <offer-1@acme.com>\r\nDate: " + time.Now().Add(time.Minute).Format(time.RFC1123Z) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nWe are pleased to offer you the position of Accountant at Acme.\r\n" +
		"--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=offer.pdf\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		strings.Repeat(strings.Repeat("A", 76)+"\r\n", attachment/78) + "--b--\r\n"
}

func r17cApplied(t *testing.T, s *EmailService) int64 {
	t.Helper()
	ctx := context.Background()
	ids, _, err := s.store.UpsertJobs(ctx, model.FormatTime(time.Now()), []model.Job{{CanonicalKey: "acme|accountant|", Source: model.ATSLever, SourceID: "1",
		URL: "https://acme.com/1", Title: "Accountant", Company: "Acme", CompanySlug: "acme"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.SetUserState(ctx, ids[0], model.StateApplied); err != nil {
		t.Fatal(err)
	}
	return ids[0]
}

// An offer whose PDF makes the mail larger than 3 MB is stepped over for good;
// the hourly check says nothing about it. The same mail with a small PDF works.
func TestBughuntR17COfferWithLargeAttachmentSkipped(t *testing.T) {
	ctx := context.Background()
	for name, size := range map[string]int{"small": 100_000, "large": 4 << 20} {
		s, st, _ := newEmailService(t)
		user, cfg := r17cMailbox(t)
		id := r17cApplied(t, s)
		r17cAppend(t, user, r17cReply(size))
		if err := s.SaveIMAP(ctx, cfg, "pw", false); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := s.CheckResponses(ctx); err != nil {
				t.Fatal(err)
			}
		}
		log, _ := s.ResponseLog(ctx, 10)
		if j, _ := st.GetJob(ctx, id); j.UserState != model.StateOffer {
			t.Errorf("%s: state %q, %d logged replies, marker %+v", name, j.UserState, len(log), s.loadResponseState(ctx))
		}
	}
}

// Passing check: after a UIDVALIDITY change the same mail is read again and
// does not undo what the user set in between.
func TestBughuntR17CReplyReadTwice(t *testing.T) {
	ctx := context.Background()
	s, st, _ := newEmailService(t)
	user, cfg := r17cMailbox(t)
	id := r17cApplied(t, s)
	r17cAppend(t, user, r17cReply(1000))
	if err := s.SaveIMAP(ctx, cfg, "pw", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckResponses(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, id, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting(ctx, settingIMAPResponseState, `{"uidValidity":99,"lastUid":50}`); err != nil {
		t.Fatal(err)
	}
	sum, err := s.CheckResponses(ctx)
	if err != nil || sum.Duplicates != 1 {
		t.Errorf("%+v %v", sum, err)
	}
	if j, _ := st.GetJob(ctx, id); j.UserState != model.StateApplied {
		t.Errorf("state %q", j.UserState)
	}
}
