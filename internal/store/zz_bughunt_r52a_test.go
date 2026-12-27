// file: internal/store/zz_bughunt_r52a_test.go
package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r52Must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func r52Jobs(t *testing.T, feed ...string) (*Store, []int64) {
	t.Helper()
	st, err := Open(":memory:")
	r52Must(t, err)
	t.Cleanup(func() { st.Close() })
	var jobs []model.Job
	for i, s := range []string{"a", "b", "c"} {
		jobs = append(jobs, model.Job{CanonicalKey: s + "|nurse|izmir", Source: model.ATSLever, SourceID: s, URL: "https://x.example/" + s, Title: "Nurse", Company: s, CompanySlug: s, DeadlineAt: feed[i]})
	}
	ids, _, err := st.UpsertJobs(context.Background(), "2027-01-01T10:00:00Z", jobs)
	r52Must(t, err)
	return st, ids
}

func r52Deadline(t *testing.T, st *Store, id int64) (d string) {
	t.Helper()
	r52Must(t, st.db.QueryRow(`SELECT deadline_at FROM jobs WHERE id = ?`, id).Scan(&d))
	return d
}

// Undoing one merge of a chain (c into b, b into a) must not give a the date that
// b's posting had: nobody ever gave it to a.
func TestR52UndoInAChainOfMerges(t *testing.T) {
	const feedA, feedB, typed, at = "2027-03-01T23:59:59Z", "2027-01-15T23:59:59Z", "2027-02-10T23:59:59Z", "2027-01-02T10:00:00Z"
	ctx := context.Background()
	for _, c := range []struct {
		name string
		undo []int
	}{
		{"control: nothing undone", nil},
		{"control: b, then c", []int{1, 2}},
		{"c only", []int{2}},
		{"c, then b", []int{2, 1}},
	} {
		st, ids := r52Jobs(t, feedA, feedB, "")
		r52Must(t, st.SetUserField(ctx, ids[2], "deadline", typed))
		r52Must(t, st.MergeJobs(ctx, ids[2], ids[1], at))
		r52Must(t, st.MergeJobs(ctx, ids[1], ids[0], at))
		for _, i := range c.undo {
			r52Must(t, st.UnmergeJob(ctx, ids[i]))
		}
		if d := r52Deadline(t, st, ids[0]); d == feedB || len(c.undo) == 2 && d != feedA {
			t.Errorf("%s: deadline of a is %q; its posting says %q", c.name, d, feedA)
		}
	}
}

// Like the star, a typed deadline belongs to the copy that is still merged.
func TestR52DeadlineOfTheOtherCopy(t *testing.T) {
	const first, second, at = "2027-02-10T23:59:59Z", "2027-02-20T23:59:59Z", "2027-01-02T10:00:00Z"
	ctx := context.Background()
	for _, c := range []struct {
		name string
		undo []int
		want string
	}{
		{"control: both merged", nil, first},
		{"control: second undone", []int{2}, first},
		{"first undone", []int{1}, second},
		{"control: both undone", []int{1, 2}, ""},
	} {
		st, ids := r52Jobs(t, "", "", "")
		for i, d := range map[int]string{1: first, 2: second} {
			r52Must(t, st.SetUserField(ctx, ids[i], "deadline", d))
		}
		for _, i := range []int{1, 2} {
			r52Must(t, st.MergeJobs(ctx, ids[i], ids[0], at))
		}
		for _, i := range c.undo {
			r52Must(t, st.UnmergeJob(ctx, ids[i]))
		}
		if d := r52Deadline(t, st, ids[0]); d != c.want {
			t.Errorf("%s: deadline %q, want %q", c.name, d, c.want)
		}
	}
}
