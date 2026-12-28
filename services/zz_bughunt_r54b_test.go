// file: services/zz_bughunt_r54b_test.go
package services

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Google shows an app password in four groups; copied from its page the gaps
// are no-break spaces, which no mail server takes.
func TestR54BPastedAppPassword(t *testing.T) {
	for name, typed := range map[string]string{
		"control: as one word":     "abcdefghijklmnop",
		"control: ordinary spaces": "abcd efgh ijkl mnop",
		"no-break spaces":          "abcd\u00a0efgh\u00a0ijkl\u00a0mnop",
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _ := newEmailService(t)
			got := ""
			s.fetchIMAP = func(_ context.Context, _ emailimport.IMAPConfig, pw string, st emailimport.IMAPState) (emailimport.FetchResult, error) {
				got = pw
				return emailimport.FetchResult{State: st}, nil
			}
			if err := s.SaveIMAP(t.Context(), emailimport.IMAPConfig{Host: "imap.gmail.com", Username: "a@gmail.com"}, typed, false); err != nil {
				t.Fatal(err)
			}
			if _, err := s.CheckIMAP(t.Context()); err != nil {
				t.Fatal(err)
			}
			if strings.ReplaceAll(got, " ", "") != "abcdefghijklmnop" {
				t.Errorf("the server gets %q", got)
			}
		})
	}
}

// A month of alerts holds more jobs than one call adds; all are ticked.
func TestR54BMonthOfAlerts(t *testing.T) {
	for _, n := range []int{200, 240} {
		s, _, _ := newEmailService(t)
		var sb strings.Builder
		for i := range n {
			fmt.Fprintf(&sb, "Nurse %d\nAcme %d\nLeeds\nView job: https://www.linkedin.com/comm/jobs/view/%d/\n\n", i, i, 4000000000+i)
		}
		pv, err := s.ParseText(t.Context(), sb.String())
		if err != nil || len(pv.Candidates) != n {
			t.Fatalf("control: %d candidates, %v", len(pv.Candidates), err)
		}
		sum, err := s.AddCandidates(t.Context(), pv.Candidates)
		if err != nil || sum.Created != n {
			t.Errorf("%d offered: %d added, %v", n, sum.Created, err)
		}
	}
}

// The invitation came in the morning, the job is marked as applied at night:
// TargetsFor has a day of slack for that, but the hourly check read the mail.
func TestR54BMarkedAfterTheMail(t *testing.T) {
	for _, checkedBefore := range []bool{false, true} {
		s, st, _ := newEmailService(t)
		id := serviceJob(t, st, "acme", "Acme", "Nurse", model.StateSaved)
		mail := []byte("From: Acme HR <hr@acme.example>\r\nSubject: Interview invitation\r\nMessage-Id: <1@acme.example>\r\nDate: " +
			time.Now().Add(-3*time.Hour).Format(time.RFC1123Z) + "\r\nContent-Type: text/plain\r\n\r\nWe would like to invite you to an interview for the Nurse position at Acme.\r\n")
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
		if checkedBefore {
			if _, err := s.CheckResponses(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if err := st.SetUserState(t.Context(), id, model.StateApplied); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CheckResponses(t.Context()); err != nil {
			t.Fatal(err)
		}
		if j, _ := st.GetJob(t.Context(), id); j.UserState != model.StateInterview {
			t.Errorf("checked before marking: %v: state %q", checkedBefore, j.UserState)
		}
	}
}
