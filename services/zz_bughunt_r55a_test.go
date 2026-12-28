// file: services/zz_bughunt_r55a_test.go
package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func r55aMailbox(t *testing.T, s *EmailService, text string) {
	t.Helper()
	mail := []byte("From: Acme HR <hr@acme.example>\r\nSubject: Your application\r\nMessage-Id: <1@acme.example>\r\nDate: " +
		time.Now().Add(-3*time.Hour).Format(time.RFC1123Z) + "\r\nContent-Type: text/plain\r\n\r\n" + text + "\r\n")
	read := false
	s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		res := emailimport.FetchResult{State: emailimport.IMAPState{UIDValidity: 1, LastUID: 1}}
		if !read {
			res.Messages = [][]byte{mail}
		}
		read = true
		return res, nil
	}
	if err := s.SaveIMAP(t.Context(), emailimport.IMAPConfig{Host: "imap.acme.example", Username: "me@x.example"}, "pw", false); err != nil {
		t.Fatal(err)
	}
}

const r55aRejection = "Thank you for your interest in Acme. We regret to inform you that you have not been selected to move forward."

// One rejection of an employer answers one application. When the user has
// recorded it by hand, the waiting mail must not reject another one an hour later.
func TestR55AWaitingRejectionHitsAnotherApplication(t *testing.T) {
	for _, c := range []struct {
		name   string
		second model.UserState // of the other job when the mail is read
		byHand bool            // the user records the rejection of the first job
	}{
		{"control: both open, nothing recorded", model.StateApplied, false},
		{"both open, the user records the rejection", model.StateApplied, true},
		{"the user applies to the second job after the rejection of the first", model.StateSaved, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			cook := serviceJob(t, st, "acme", "Acme", "Cook", model.StateApplied)
			nurse := serviceJob(t, st, "acme", "Acme", "Nurse", c.second)
			r55aMailbox(t, s, r55aRejection)
			if c.byHand && c.second == model.StateSaved { // read in the mail program first
				if err := st.SetUserState(t.Context(), cook, model.StateRejected); err != nil {
					t.Fatal(err)
				}
			}
			if sum, err := s.CheckResponses(t.Context()); err != nil || sum.Unmatched != 1 {
				t.Fatalf("control: %+v %v", sum, err)
			}
			if c.byHand && c.second == model.StateApplied {
				if err := st.SetUserState(t.Context(), cook, model.StateRejected); err != nil {
					t.Fatal(err)
				}
			}
			if c.second == model.StateSaved {
				if err := st.SetUserState(t.Context(), nurse, model.StateApplied); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.CheckResponses(t.Context()); err != nil { // an hour later
				t.Fatal(err)
			}
			if j, _ := st.GetJob(t.Context(), nurse); j.UserState != model.StateApplied {
				t.Errorf("the application as Nurse is now %q", j.UserState)
			}
		})
	}
}

// A mail that waits is kept in full. When the mailbox is disconnected nothing
// checks any more, so it stays in the database and in every backup.
func TestR55AWaitingMailOutlivesTheMailbox(t *testing.T) {
	const secret = "PRIVATE-BODY-LINE"
	kept := func(t *testing.T, s *EmailService) bool {
		v, _ := s.store.GetSetting(t.Context(), settingIMAPWaiting)
		return strings.Contains(v, secret)
	}
	for _, c := range []struct {
		name string
		do   func(*testing.T, *EmailService) error
	}{
		{"control: another mailbox", func(t *testing.T, s *EmailService) error {
			return s.SaveIMAP(t.Context(), emailimport.IMAPConfig{Host: "imap.other.example", Username: "me@y.example"}, "pw", false)
		}},
		{"password removed", func(t *testing.T, s *EmailService) error {
			return s.SaveIMAP(t.Context(), emailimport.IMAPConfig{Host: "imap.acme.example", Username: "me@x.example"}, "", true)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, _, _ := newEmailService(t)
			r55aMailbox(t, s, r55aRejection+"\r\n\r\n"+strings.Repeat("Further information. ", 60)+secret)
			if _, err := s.CheckResponses(t.Context()); err != nil {
				t.Fatal(err)
			}
			if !kept(t, s) {
				t.Fatal("control: the mail does not wait")
			}
			if err := c.do(t, s); err != nil {
				t.Fatal(err)
			}
			s.autoCheckResponses(t.Context()) // the hourly check
			if kept(t, s) {
				t.Error("the whole mail is still stored")
			}
		})
	}
}
