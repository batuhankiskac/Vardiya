package store_test

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// "Interview" was set by mistake and taken back. When the real one comes and an answer
// after it is corrected to "interview", the week must count it: the job stands there.
func TestR93BInterviewAfterOneTakenBack(t *testing.T) {
	for _, c := range []struct {
		name                  string
		path                  []model.UserState
		interviews, responses int
	}{
		{"control: interview", []model.UserState{"applied", "interview"}, 1, 1},
		{"control: taken back", []model.UserState{"applied", "interview", "applied"}, 0, 0},
		{"control: taken back, then the real one", []model.UserState{"applied", "interview", "applied", "interview"}, 1, 1},
		{"control: an offer corrected to interview", []model.UserState{"applied", "interview", "offer", "interview"}, 1, 1},
		{"taken back, then an offer corrected to interview", []model.UserState{"applied", "interview", "applied", "offer", "interview"}, 1, 1},
		{"taken back, then a rejection corrected to interview", []model.UserState{"applied", "interview", "applied", "rejected", "interview"}, 1, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			st, id := r43Store(t)
			for _, s := range c.path {
				if err := st.SetUserState(ctx, id, s); err != nil {
					t.Fatal(err)
				}
			}
			w, err := st.WeeklySummary(ctx, "2020-01-01T00:00:00Z")
			if err != nil || w.Applied != 1 {
				t.Fatalf("control: %+v %v", w, err)
			}
			if w.Interviews != c.interviews || w.Responses != c.responses {
				t.Errorf("interviews %d, responses %d, want %d and %d", w.Interviews, w.Responses, c.interviews, c.responses)
			}
		})
	}
}
