package store_test

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR44HiddenAndBackInStateList(t *testing.T) {
	ctx := context.Background()
	st, id := r43Store(t)
	if _, err := st.DB().Exec(`INSERT INTO job_state_history(job_id, from_state, to_state, at) VALUES (?, 'new', 'applied', '2026-12-01T09:00:00Z')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET user_state = 'applied' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	for _, s := range []model.UserState{model.StateHidden, model.StateApplied} {
		if err := st.SetUserState(ctx, id, s); err != nil {
			t.Fatal(err)
		}
	}
	jobs, err := st.ListTracked(ctx)
	if err != nil || len(jobs) != 1 {
		t.Fatal(jobs, err)
	}
	if jobs[0].AppliedAt != "2026-12-01T09:00:00Z" {
		t.Errorf("applied at %s, want 1 December", jobs[0].AppliedAt)
	}
	if w, _ := st.WeeklySummary(ctx, "2026-12-08T00:00:00Z"); w.Applied != 0 {
		t.Errorf("%d new applications since 8 December, want 0", w.Applied)
	}
}

func TestR44UndoneOfferIsNoNewInterview(t *testing.T) {
	st, id := r43Store(t)
	for _, h := range [][3]string{{"new", "applied", "2026-12-01T09:00:00Z"}, {"applied", "interview", "2026-12-05T09:00:00Z"},
		{"interview", "offer", "2026-12-22T09:00:00Z"}, {"offer", "interview", "2026-12-22T09:01:00Z"}} {
		if _, err := st.DB().Exec(`INSERT INTO job_state_history(job_id, from_state, to_state, at) VALUES (?,?,?,?)`, id, h[0], h[1], h[2]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET user_state = 'interview' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	w, err := st.WeeklySummary(context.Background(), "2026-12-21T00:00:00Z")
	if err != nil || w.Interviews != 0 || w.Responses != 0 || w.Offers != 0 {
		t.Errorf("week: %+v %v, want zeros", w, err)
	}
}
