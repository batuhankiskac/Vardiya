package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 65, reviewer A: the deadline a merged copy gives.

func r65aRefresh(t *testing.T, s *Store, key, slug string, src model.ATS, sid, deadline string) {
	t.Helper()
	j := job("acme", "Hemşire", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, sid)
	j.CanonicalKey, j.CompanySlug, j.Source, j.DeadlineAt = key, slug, src, deadline
	j.URL = "https://" + slug + ".example/" + sid
	j.Postings = []model.Posting{{Source: src, SourceID: sid, URL: j.URL}}
	_, err := s.ApplyFetch(context.Background(), slug, r59bDay2, []model.Job{j})
	r59bMust(t, err)
}

func r65aOwn(t *testing.T, s *Store, id int64) (key, slug string, src model.ATS, sid string) {
	t.Helper()
	r59bMust(t, s.DB().QueryRow(`SELECT canonical_key, company_slug, source, source_id FROM jobs WHERE id = ?`, id).Scan(&key, &slug, &src, &sid))
	return
}

// A search site that also lists the kept job is read again: it names no deadline, the
// copy's one stays the copy's and goes with the undo.
func TestR65AFeedRefreshKeepsTheMark(t *testing.T) {
	a := r64aDay(10)
	for _, c := range []struct {
		name, deadline string
		feed           bool
		want           string
	}{
		{"control: no refresh of a search site", "", false, ""},
		{"a search site without a deadline", "", true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, dup := r59bPair(t, func(_, d *model.Job) { d.DeadlineAt = a })
			r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
			key, slug, src, sid := r65aOwn(t, s, kept)
			if src.IsFeed() {
				t.Fatalf("setup: %s is a feed", src)
			}
			r65aRefresh(t, s, key, slug, src, sid, "")
			if c.feed {
				r65aRefresh(t, s, key, "linkedin-feed", "kariyer", "li1", c.deadline)
			}
			if got := r64aDeadline(t, s, kept); got != a {
				t.Fatalf("setup: %q", got)
			}
			r59bMust(t, s.UnmergeJob(ctx, dup))
			if got := r64aDeadline(t, s, kept); got != c.want {
				t.Errorf("after the undo: deadline %q, want %q", got, c.want)
			}
		})
	}
}

// The kept posting's own text names a deadline, read by the AI after the merge.
func TestR65AOwnDeadlineReadAfterTheMerge(t *testing.T) {
	a, own := r64aDay(20), r64aDay(5)
	for _, c := range []struct {
		name, board  string
		merge, typed bool
		want         string
	}{
		{"control: no merge", "", false, false, own},
		{"control: the board names one", r64aDay(7), true, false, r64aDay(7)},
		{"control: typed by the user", "", true, true, r64aDay(9)},
		{"deadline of the copy", "", true, false, own},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, dup := r59bPair(t, func(k, d *model.Job) { k.DeadlineAt, d.DeadlineAt = c.board, a })
			if c.merge {
				r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
			}
			if c.typed {
				r59bMust(t, s.SetUserField(ctx, kept, "deadline", r64aDay(9)))
			}
			r59bMust(t, s.ApplyExtraction(ctx, kept, Patch{DeadlineAt: own}, r59bDay2))
			if got := r64aDeadline(t, s, kept); got != c.want {
				t.Errorf("deadline %q, want %q", got, c.want)
			}
			if c.merge {
				r59bMust(t, s.UnmergeJob(ctx, dup))
				if got := r64aDeadline(t, s, kept); got != c.want {
					t.Errorf("after the undo: %q, want %q", got, c.want)
				}
			}
		})
	}
}

// The board publishes the kept opening under a new number; the copy is still online.
func TestR65ARepublishedKeepsTheCopysDeadline(t *testing.T) {
	a := r64aDay(10)
	for _, c := range []struct {
		name, own string
		merge     bool
		want      string
	}{
		{"control: its own old deadline is over", r64aDay(4), false, ""},
		{"deadline of the copy", "", true, a},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, dup := r59bPair(t, func(k, d *model.Job) { k.DeadlineAt, d.DeadlineAt = c.own, a })
			if c.merge {
				r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
			}
			key, slug, src, _ := r65aOwn(t, s, kept)
			r65aRefresh(t, s, key, slug, src, "a2", "")
			if got := r64aDeadline(t, s, kept); got != c.want {
				t.Errorf("deadline %q, want %q", got, c.want)
			}
		})
	}
}

// The user confirms the copy's day in the field editor; it is theirs then.
func TestR65ATypedSameDay(t *testing.T) {
	a := r64aDay(10)
	for _, c := range []struct{ name, typed, want string }{
		{"control: another day", r64aDay(12), r64aDay(12)},
		{"the same day", a, a},
	} {
		s, kept, dup := r59bPair(t, func(_, d *model.Job) { d.DeadlineAt = a })
		r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
		r59bMust(t, s.SetUserField(ctx, kept, "deadline", c.typed))
		r59bMust(t, s.UnmergeJob(ctx, dup))
		if got := r64aDeadline(t, s, kept); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A chain: the first copy's deadline went with it to the last job.
func TestR65AChainLeavesNoDeadline(t *testing.T) {
	s, k1, a := r59bPair(t, func(_, d *model.Job) { d.DeadlineAt = r64aDay(10) })
	k2 := r64aAdd(t, s, 2, "")
	r59bMust(t, s.MergeJobs(ctx, a, k1, r59bDay2))
	r59bMust(t, s.MergeJobs(ctx, k1, k2, r59bDay2))
	if got := r64aDeadline(t, s, k2); got != r64aDay(10) {
		t.Fatalf("setup: %q", got)
	}
	r59bMust(t, s.UnmergeJob(ctx, k1))
	if got := r64aDeadline(t, s, k1); got != "" {
		t.Errorf("nothing is merged into it: %q", got)
	}
	if got := r64aDeadline(t, s, k2); got != r64aDay(10) {
		t.Errorf("the copy is still merged into it: %q", got)
	}
	r59bMust(t, s.UnmergeJob(ctx, a))
	if got := r64aDeadline(t, s, k2); got != "" {
		t.Errorf("after both: %q", got)
	}
}

// Of three copies the first is no longer online.
func TestR65AOfflineCopyHidesAnother(t *testing.T) {
	a, b, d3 := r64aDay(10), r64aDay(12), r64aDay(14)
	for _, off := range []bool{false, true} {
		s, kept, d1 := r59bPair(t, func(_, d *model.Job) { d.DeadlineAt = a })
		c2, c3 := r64aAdd(t, s, 2, b), r64aAdd(t, s, 3, d3)
		if off {
			_, err := s.DB().Exec(`UPDATE job_sources SET active = 0 WHERE job_id = ?`, d1)
			r59bMust(t, err)
		}
		for _, d := range []int64{d1, c2, c3} {
			r59bMust(t, s.MergeJobs(ctx, d, kept, r59bDay2))
		}
		r59bMust(t, s.UnmergeJob(ctx, c2))
		want := a
		if off {
			want = d3
		}
		if got := r64aDeadline(t, s, kept); got != want {
			t.Errorf("off=%v: %q, want %q", off, got, want)
		}
	}
}
