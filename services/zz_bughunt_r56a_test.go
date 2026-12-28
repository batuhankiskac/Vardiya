package services

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// An application that was closed last year has nothing to do with today's
// invitation, which came before the user marked the new job as applied.
func TestR56AInvitationWaitsBesideAnOldApplication(t *testing.T) {
	const plain = "Thank you for applying to Acme. We would like to invite you to an interview on Monday at 10:00."
	const titled = "Thank you for applying for the Software Developer position at Acme. We would like to invite you to an interview on Monday at 10:00."
	for _, c := range []struct {
		name, text, title string
		old, marked       bool // an old rejected application; the new job is marked before the mail is read
	}{
		{"control: no old application", plain, "Yazılım Geliştirici", false, false},
		{"control: old application, marked in time", plain, "Yazılım Geliştirici", true, true},
		{"control: named, old application, marked in time", titled, "Yazılım Geliştirici", true, true},
		{"control: named, no old application", titled, "Yazılım Geliştirici", false, false},
		{"old rejected application", plain, "Yazılım Geliştirici", true, false},
		{"old rejected application, title in English", titled, "Yazılım Geliştirici", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			ctx := t.Context()
			if c.old {
				old := serviceJob(t, st, "acme", "Acme", "Aşçı", model.StateApplied)
				if err := st.SetUserState(ctx, old, model.StateRejected); err != nil {
					t.Fatal(err)
				}
				if _, err := st.DB().Exec(`UPDATE job_state_history SET at = '2025-02-01T09:00:00Z' WHERE job_id = ?`, old); err != nil {
					t.Fatal(err)
				}
			}
			state := model.StateSaved
			if c.marked {
				state = model.StateApplied
			}
			job := serviceJob(t, st, "acme", "Acme", c.title, state)
			mail := []byte("From: Acme HR <hr@acme.example>\r\nSubject: Your application\r\nMessage-Id: <1@acme.example>\r\nDate: " +
				time.Now().Add(-time.Hour).Format(time.RFC1123Z) + "\r\nContent-Type: text/plain\r\n\r\n" + c.text + "\r\n")
			read := false
			s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
				res := emailimport.FetchResult{State: emailimport.IMAPState{UIDValidity: 1, LastUID: 1}}
				if !read {
					res.Messages = [][]byte{mail}
				}
				read = true
				return res, nil
			}
			if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.x.example", Username: "me@x.example"}, "pw", false); err != nil {
				t.Fatal(err)
			}
			if sum, err := s.CheckResponses(ctx); err != nil || sum.Detected != 1 {
				t.Fatalf("control: %+v %v", sum, err)
			}
			if !c.marked {
				if err := st.SetUserState(ctx, job, model.StateApplied); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.CheckResponses(ctx); err != nil { // an hour later
				t.Fatal(err)
			}
			if j, _ := st.GetJob(ctx, job); j.UserState != model.StateInterview {
				t.Errorf("the job is %q, want interview", j.UserState)
			}
		})
	}
}
