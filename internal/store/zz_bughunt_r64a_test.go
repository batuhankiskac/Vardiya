package store

import (
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 64, reviewer A: merges and their undo.

func r64aDay(days int) string {
	return model.FormatTime(time.Now().UTC().AddDate(0, 0, days).Truncate(time.Hour))
}

func r64aAdd(t *testing.T, s *Store, n int, deadline string) int64 {
	t.Helper()
	slug := fmt.Sprintf("board%d-acme", n)
	b := job("acme", "Hemşire", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, fmt.Sprint("x", n))
	b.CanonicalKey, b.CompanySlug, b.Source, b.URL, b.DeadlineAt = slug+"|hemsire|ankara", slug, "kariyer", fmt.Sprintf("https://kariyer.example/x%d", n), deadline
	b.Postings = []model.Posting{{Source: b.Source, SourceID: fmt.Sprint("x", n), URL: b.URL}}
	_, err := s.ApplyFetch(ctx, slug, r59bDay1, []model.Job{b})
	r59bMust(t, err)
	var id int64
	r59bMust(t, s.DB().QueryRow(`SELECT id FROM jobs WHERE company_slug = ?`, slug).Scan(&id))
	return id
}

func r64aDeadline(t *testing.T, s *Store, id int64) (d string) {
	t.Helper()
	r59bMust(t, s.DB().QueryRow(`SELECT deadline_at FROM jobs WHERE id = ?`, id).Scan(&d))
	return d
}

// Whatever the order, once every merge is undone the kept job has its own deadline again.
func TestR64AUndoInAnyOrder(t *testing.T) {
	a, b := r64aDay(10), r64aDay(20)
	for _, c := range []struct {
		name  string
		typed bool // the user typed the deadline of the second copy
		first int  // copy undone first
		own   string
	}{
		{"control: last merge undone first", true, 1, ""},
		{"control: nothing typed", false, 0, ""},
		{"control: nothing typed, last first", false, 1, ""},
		{"control: the kept posting names one", true, 0, r64aDay(5)},
		{"first merge undone first", true, 0, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, d1 := r59bPair(t, func(k, d *model.Job) { k.DeadlineAt, d.DeadlineAt = c.own, a })
			d2 := r64aAdd(t, s, 2, b)
			if c.typed {
				r59bMust(t, s.SetUserField(ctx, d2, "deadline", b))
			}
			r59bMust(t, s.MergeJobs(ctx, d1, kept, r59bDay2))
			r59bMust(t, s.MergeJobs(ctx, d2, kept, r59bDay2))
			ds := []int64{d1, d2}
			r59bMust(t, s.UnmergeJob(ctx, ds[c.first]))
			r59bMust(t, s.UnmergeJob(ctx, ds[1-c.first]))
			if got := r64aDeadline(t, s, kept); got != c.own {
				t.Errorf("nothing is merged any more: deadline %q, want its own %q", got, c.own)
			}
		})
	}
}

// Between merge and undo the postings are read again.
func TestR64AUndoAfterARefresh(t *testing.T) {
	a, b := r64aDay(10), r64aDay(20)
	refresh := func(t *testing.T, s *Store, id int64, deadline string) {
		var slug, key, src, sid, url string
		r59bMust(t, s.DB().QueryRow(`SELECT company_slug, canonical_key, source, source_id, url FROM jobs WHERE id = ?`, id).Scan(&slug, &key, &src, &sid, &url))
		j := job("acme", "Hemşire", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, sid)
		j.CanonicalKey, j.CompanySlug, j.Source, j.URL, j.DeadlineAt = key, slug, model.ATS(src), url, deadline
		j.Postings = []model.Posting{{Source: j.Source, SourceID: sid, URL: url}}
		_, err := s.ApplyFetch(ctx, slug, r59bDay2, []model.Job{j})
		r59bMust(t, err)
	}
	for _, c := range []struct {
		name string
		kept string // deadline the kept posting names now
		dup  string
		want string
	}{
		{"control: nothing new", "", a, ""},
		{"control: the kept posting names another day", b, a, b},
		{"the kept posting names the same day itself", a, a, a},
		{"the copy's posting is extended", "", b, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, dup := r59bPair(t, func(_, d *model.Job) { d.DeadlineAt = a })
			r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
			if got := r64aDeadline(t, s, kept); got != a {
				t.Fatalf("setup: %q", got)
			}
			refresh(t, s, kept, c.kept)
			refresh(t, s, dup, c.dup)
			r59bMust(t, s.UnmergeJob(ctx, dup))
			if got := r64aDeadline(t, s, kept); got != c.want {
				t.Errorf("deadline %q, want %q", got, c.want)
			}
		})
	}
}

// Notes written before the merge are no work done since.
func TestR64AUndoHidesAgain(t *testing.T) {
	for _, c := range []struct {
		name          string
		before, since string
		state         model.UserState
		want          model.UserState
	}{
		{"control: hidden without notes", "", "", model.StateHidden, model.StateHidden},
		{"control: notes written since", "", "Phoned them", model.StateHidden, model.StateSaved},
		{"hidden with a note on why", "Pay is too low", "", model.StateHidden, model.StateHidden},
		{"new with a note", "Look at it later", "", model.StateNew, model.StateNew},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, kept, dup := r59bPair(t, nil)
			if c.before != "" {
				r59bMust(t, s.SaveTracking(ctx, kept, model.TrackingUpdate{Notes: c.before}))
			}
			if c.state != model.StateNew {
				r59bMust(t, s.SetUserState(ctx, kept, c.state))
			}
			r59bMust(t, s.SetUserState(ctx, dup, model.StateSaved))
			r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
			if c.since != "" {
				r59bMust(t, s.SaveTracking(ctx, kept, model.TrackingUpdate{Notes: c.since}))
			}
			r59bMust(t, s.UnmergeJob(ctx, dup))
			j, err := s.GetJob(ctx, kept)
			r59bMust(t, err)
			if j.UserState != c.want {
				t.Errorf("kept job is %q after the undo, want %q", j.UserState, c.want)
			}
		})
	}
}
