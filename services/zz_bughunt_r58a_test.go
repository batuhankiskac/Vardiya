package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// The old application already has its letter: the new one, read before the user
// marked the second job as applied, is about the second job.
func TestR58ARejectionWaitsWhenTheOldJobHasItsLetter(t *testing.T) {
	for _, c := range []struct {
		name   string
		closed time.Duration
		letter bool // the mail that rejected the first job is in the log
		want   model.UserState
	}{
		{"control: closed 200 days ago", 200 * 24 * time.Hour, true, model.StateRejected},
		{"control: closed by hand 60 days ago, no letter yet", 60 * 24 * time.Hour, false, model.StateApplied},
		{"rejected by mail 60 days ago", 60 * 24 * time.Hour, true, model.StateRejected},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			ctx := t.Context()
			cook := serviceJob(t, st, "acme", "Acme", "Cook", model.StateApplied)
			nurse := serviceJob(t, st, "acme", "Acme", "Nurse", model.StateSaved)
			if err := st.SetUserState(ctx, cook, model.StateRejected); err != nil {
				t.Fatal(err)
			}
			at := model.FormatTime(time.Now().Add(-c.closed))
			if _, err := st.DB().Exec(`UPDATE job_state_history SET at = ? WHERE job_id = ?`, at, cook); err != nil {
				t.Fatal(err)
			}
			if c.letter {
				if _, err := st.RecordEmailResponse(ctx, model.EmailResponse{MessageID: "old@acme.example", JobID: cook, Kind: string(emailimport.ResponseRejected), Subject: "Your application", FromAddr: "hr@acme.example", ReceivedAt: at, FromState: "applied", ToState: "rejected"}); err != nil {
					t.Fatal(err)
				}
			}
			r55aMailbox(t, s, r55aRejection)
			if sum, err := s.CheckResponses(ctx); err != nil || sum.Unmatched != 1 {
				t.Fatalf("control: %+v %v", sum, err)
			}
			if err := st.SetUserState(ctx, nurse, model.StateApplied); err != nil { // the user catches up
				t.Fatal(err)
			}
			if _, err := s.CheckResponses(ctx); err != nil {
				t.Fatal(err)
			}
			if j, _ := st.GetJob(ctx, nurse); j.UserState != c.want {
				t.Errorf("Nurse is %q, want %q", j.UserState, c.want)
			}
		})
	}
}

// A check of the old settings that ends after the new ones were saved says nothing about them.
func TestR58AReplyErrorOfOldSettings(t *testing.T) {
	for _, during := range []bool{false, true} {
		s, _, _ := newEmailService(t)
		ctx := t.Context()
		save := func(pw string) {
			if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.acme.example", Username: "me@x.example"}, pw, false); err != nil {
				t.Fatal(err)
			}
		}
		save("wrong")
		s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
			if during {
				save("right") // the user corrects the password while the server is slow
			}
			return emailimport.FetchResult{}, errors.New("login refused")
		}
		s.autoCheckResponses(ctx)
		if !during {
			if v, _ := s.GetIMAP(ctx); v.ReplyCheckError == "" {
				t.Fatal("control: the failure is not told")
			}
			save("right")
		}
		if v, _ := s.GetIMAP(ctx); v.ReplyCheckError != "" {
			t.Errorf("saved during the check %v: the new settings are said to fail: %q", during, v.ReplyCheckError)
		}
	}
}
