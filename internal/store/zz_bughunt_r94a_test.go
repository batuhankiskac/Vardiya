package store_test

import (
	"context"
	"math/rand"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Random series of states against a simple model: what was reached after the last step back
// to waiting stands, but for an offer or a rejection corrected to an earlier answer.
func TestR94AStandingAnswerAgainstAModel(t *testing.T) {
	ctx := context.Background()
	all := []model.UserState{"applied", "interview", "offer", "rejected", "saved", "preparing", "new", "hidden"}
	r := rand.New(rand.NewSource(94))
	for n := 0; n < 80; n++ {
		st, id := r43Store(t)
		path := []model.UserState{"applied"}
		for k := r.Intn(8); k >= 0; k-- {
			path = append(path, all[r.Intn(len(all))])
		}
		cur := model.UserState("new")
		interview, offer := false, false
		for _, s := range path {
			if err := st.SetUserState(ctx, id, s); err != nil {
				t.Fatal(err)
			}
			if s == cur {
				continue
			}
			cur = s
			switch s {
			case "applied", "saved", "preparing", "new":
				interview, offer = false, false
			case "interview":
				interview, offer = true, false
			case "offer":
				offer = true
			}
		}
		w, err := st.WeeklySummary(ctx, "2020-01-01T00:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		if (w.Interviews == 1) != interview || (w.Offers == 1) != offer {
			t.Errorf("%v: interviews %d want %v, offers %d want %v", path, w.Interviews, interview, w.Offers, offer)
		}
		st.Close()
	}
}
