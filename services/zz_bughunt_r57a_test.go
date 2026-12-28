package services

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The letter that follows a rejection told by phone days ago is about that
// application. It must not wait for, and reject, the next one.
func TestR57ALateRejectionLetterHitsANewApplication(t *testing.T) {
	for _, c := range []struct {
		name   string
		closed time.Duration // before now: the user recorded the rejection as Cook
	}{
		{"control: recorded an hour ago", time.Hour},
		{"control: recorded yesterday", 20 * time.Hour},
		{"recorded three days ago", 72 * time.Hour},
		{"recorded a week ago", 7 * 24 * time.Hour},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, st, _ := newEmailService(t)
			ctx := t.Context()
			cook := serviceJob(t, st, "acme", "Acme", "Cook", model.StateApplied)
			nurse := serviceJob(t, st, "acme", "Acme", "Nurse", model.StateSaved)
			if err := st.SetUserState(ctx, cook, model.StateRejected); err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB().Exec(`UPDATE job_state_history SET at = ? WHERE job_id = ?`, model.FormatTime(time.Now().Add(-c.closed)), cook); err != nil {
				t.Fatal(err)
			}
			r55aMailbox(t, s, r55aRejection)
			if sum, err := s.CheckResponses(ctx); err != nil || sum.Unmatched != 1 {
				t.Fatalf("control: %+v %v", sum, err)
			}
			if err := st.SetUserState(ctx, nurse, model.StateApplied); err != nil { // applied after the letter came
				t.Fatal(err)
			}
			if _, err := s.CheckResponses(ctx); err != nil { // an hour later
				t.Fatal(err)
			}
			if j, _ := st.GetJob(ctx, nurse); j.UserState != model.StateApplied {
				t.Errorf("the new application as Nurse is now %q", j.UserState)
			}
		})
	}
}
