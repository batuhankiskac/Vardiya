// file: internal/store/zz_bughunt_r51a_test.go
package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r51Must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func r51Jobs(t *testing.T) (*Store, []int64) {
	t.Helper()
	st, err := Open(":memory:")
	r51Must(t, err)
	t.Cleanup(func() { st.Close() })
	var jobs []model.Job
	for _, s := range []string{"a", "b", "c"} {
		jobs = append(jobs, model.Job{CanonicalKey: s + "|nurse|izmir", Source: model.ATSLever, SourceID: s, URL: "https://x.example/" + s, Title: "Nurse", Company: s, CompanySlug: s})
	}
	ids, _, err := st.UpsertJobs(context.Background(), "2027-01-01T10:00:00Z", jobs)
	r51Must(t, err)
	return st, ids
}

func r51State(t *testing.T, st *Store, id int64) (state, deadline string) {
	t.Helper()
	r51Must(t, st.db.QueryRow(`SELECT user_state, deadline_at FROM jobs WHERE id = ?`, id).Scan(&state, &deadline))
	return state, deadline
}

// Undoing a merge takes back the star that moved, not one the user set since.
func TestR51UnmergeKeepsTheUsersOwnStar(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		since []model.UserState
		want  string
	}{
		{"control: nothing since", nil, "new"},
		{"control: star removed", []model.UserState{model.StateNew}, "new"},
		{"star removed and set again", []model.UserState{model.StateNew, model.StateSaved}, "saved"},
	} {
		st, ids := r51Jobs(t)
		r51Must(t, st.SetUserState(ctx, ids[1], model.StateSaved))
		r51Must(t, st.MergeJobs(ctx, ids[1], ids[0], "2027-01-02T10:00:00Z"))
		for _, s := range c.since {
			r51Must(t, st.SetUserState(ctx, ids[0], s))
		}
		r51Must(t, st.UnmergeJob(ctx, ids[1]))
		if got, _ := r51State(t, st, ids[0]); got != c.want {
			t.Errorf("%s: kept job is %q, want %q", c.name, got, c.want)
		}
	}
}

// With two saved copies the order of undoing does not matter.
func TestR51UnmergeTwoSavedCopies(t *testing.T) {
	ctx := context.Background()
	for name, order := range map[string][]int{"control: last merged first": {2, 1}, "first merged first": {1, 2}} {
		st, ids := r51Jobs(t)
		for _, i := range []int{1, 2} {
			r51Must(t, st.SetUserState(ctx, ids[i], model.StateSaved))
			r51Must(t, st.MergeJobs(ctx, ids[i], ids[0], "2027-01-02T10:00:00Z"))
		}
		for _, i := range order {
			r51Must(t, st.UnmergeJob(ctx, ids[i]))
		}
		if got, _ := r51State(t, st, ids[0]); got != "new" {
			t.Errorf("%s: kept job is %q after both merges were undone, want new", name, got)
		}
	}
}

// The deadline typed into the copy goes back with it.
func TestR51UnmergeGivesTheDeadlineBack(t *testing.T) {
	ctx := context.Background()
	st, ids := r51Jobs(t)
	const typed = "2027-02-10T23:59:59Z"
	r51Must(t, st.SetUserField(ctx, ids[1], "deadline", typed))
	r51Must(t, st.MergeJobs(ctx, ids[1], ids[0], "2027-01-02T10:00:00Z"))
	if _, d := r51State(t, st, ids[0]); d != typed { // control
		t.Fatalf("merged: %q", d)
	}
	r51Must(t, st.UnmergeJob(ctx, ids[1]))
	if _, d := r51State(t, st, ids[1]); d != typed { // control
		t.Errorf("copy lost its deadline: %q", d)
	}
	if _, d := r51State(t, st, ids[0]); d != "" {
		t.Errorf("the other job keeps deadline %q, which nobody gave it", d)
	}
}

// A hidden job that a merge brought back is hidden again after the undo.
func TestR51UnmergeHidesAgain(t *testing.T) {
	ctx := context.Background()
	for _, before := range []model.UserState{model.StateNew /* control */, model.StateSaved, model.StateApplied} {
		st, ids := r51Jobs(t)
		if before != model.StateNew {
			r51Must(t, st.SetUserState(ctx, ids[0], before))
		}
		r51Must(t, st.SetUserState(ctx, ids[0], model.StateHidden))
		r51Must(t, st.SetUserState(ctx, ids[1], model.StateSaved))
		r51Must(t, st.MergeJobs(ctx, ids[1], ids[0], "2027-01-02T10:00:00Z"))
		r51Must(t, st.UnmergeJob(ctx, ids[1]))
		if got, _ := r51State(t, st, ids[0]); got != "hidden" {
			t.Errorf("%s, then hidden: after the undo %q, want hidden", before, got)
		}
	}
}
