// file: internal/store/zz_bughunt_r59b_test.go
package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const (
	r59bDay1 = "2026-12-01T09:00:00Z"
	r59bDay2 = "2026-12-20T09:00:00Z"
)

func r59bMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// r59bPair stores one opening from two sources: the job to keep and its copy.
func r59bPair(t *testing.T, edit func(kept, dup *model.Job)) (s *Store, kept, dup int64) {
	t.Helper()
	s = openTest(t)
	a := job("acme", "Hemşire", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, "a1")
	b := job("acme", "Hemşire", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, "b1")
	b.CanonicalKey, b.CompanySlug, b.Source, b.URL = "kariyer-acme|hemsire|ankara", "kariyer-acme", "kariyer", "https://kariyer.example/b1"
	b.Postings = []model.Posting{{Source: b.Source, SourceID: "b1", URL: b.URL}}
	if edit != nil {
		edit(&a, &b)
	}
	_, err := s.ApplyFetch(ctx, a.CompanySlug, r59bDay1, []model.Job{a})
	r59bMust(t, err)
	_, err = s.ApplyFetch(ctx, b.CompanySlug, r59bDay1, []model.Job{b})
	r59bMust(t, err)
	r59bMust(t, s.DB().QueryRow(`SELECT id FROM jobs WHERE company_slug = 'acme'`).Scan(&kept))
	r59bMust(t, s.DB().QueryRow(`SELECT id FROM jobs WHERE company_slug = 'kariyer-acme'`).Scan(&dup))
	return s, kept, dup
}

// The board's old deadline excluded the job; the user knows a later one and typed
// it into the copy. The merge brings the deadline over, the exclusion must go.
func TestR59BMergedDeadlineTakesBackTheExclusion(t *testing.T) {
	const passed, later = "2026-12-05T20:59:59Z", "2027-01-31T20:59:59Z"
	exclude := func(t *testing.T, s *Store, id int64) {
		r59bMust(t, s.SaveMatch(ctx, id, MatchRecord{Status: model.MatchFilteredOut, Reasons: model.MatchReasons{}, Profile: "p", Hash: "h", At: r59bDay2}))
	}
	// An exclusion without a profile is in doubt: match.Recheck decides (R59A-1).
	status := func(t *testing.T, s *Store, id int64) (st, deadline string) {
		r59bMust(t, s.DB().QueryRow(`SELECT CASE WHEN match_profile = '' THEN '' ELSE match_status END, deadline_at FROM jobs WHERE id = ?`, id).Scan(&st, &deadline))
		return
	}
	old := func(kept, _ *model.Job) { kept.DeadlineAt = passed }
	t.Run("control: typed into the job itself", func(t *testing.T) {
		s, kept, _ := r59bPair(t, old)
		exclude(t, s, kept)
		r59bMust(t, s.SetUserField(ctx, kept, "deadline", later))
		if st, d := status(t, s, kept); st != "" || d != later {
			t.Fatalf("status %q, deadline %q", st, d)
		}
	})
	t.Run("control: a merge that changes nothing keeps the exclusion", func(t *testing.T) {
		s, kept, dup := r59bPair(t, old)
		exclude(t, s, kept)
		r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
		if st, d := status(t, s, kept); st != model.MatchFilteredOut || d != passed {
			t.Fatalf("status %q, deadline %q", st, d)
		}
	})
	t.Run("moved by a merge", func(t *testing.T) {
		s, kept, dup := r59bPair(t, old)
		exclude(t, s, kept)
		r59bMust(t, s.SetUserField(ctx, dup, "deadline", later))
		r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
		st, d := status(t, s, kept)
		if d != later { // control: the deadline came over (round 50)
			t.Fatalf("deadline %q", d)
		}
		if st != "" {
			t.Errorf("the job is open until %s and still %q because of the deadline of %s", d, st, passed)
		}
	})
}

// What the user corrected on the copy is not lost by the merge.
func TestR59BMergeKeepsCorrectedFields(t *testing.T) {
	for _, c := range []struct{ field, value string }{
		{"deadline", "2027-01-31T20:59:59Z"}, // control: kept since round 50
		{"remote", "remote"},
		{"employment_type", "part_time"},
		{"seniority", "junior"},
		{"role_category", "healthcare"},
	} {
		t.Run(c.field, func(t *testing.T) {
			s, kept, dup := r59bPair(t, nil)
			r59bMust(t, s.SetUserField(ctx, dup, c.field, c.value))
			if err := s.MergeJobs(ctx, dup, kept, r59bDay2); err != nil {
				return // refused, as for notes: nothing is lost
			}
			j, err := s.GetJob(ctx, kept)
			r59bMust(t, err)
			got := map[string]string{"deadline": j.DeadlineAt, "remote": string(j.Remote), "employment_type": string(j.EmploymentType),
				"seniority": j.Seniority, "role_category": j.RoleCategory}[c.field]
			if got != c.value {
				t.Errorf("the user set %s to %q, after the merge the job says %q", c.field, c.value, got)
			}
		})
	}
}

// A job of an alert mail has no text. Its copy from the board has: two postings with
// one key fill each other's gaps, and so must two the user merges.
func TestR59BMergeKeepsTheOnlyText(t *testing.T) {
	const text = "Hemodiyaliz sertifikalı hemşire arıyoruz."
	find := func(s *Store) int {
		l, err := s.ListJobs(ctx, model.JobFilter{Query: "hemodiyaliz"}, model.Page{})
		r59bMust(t, err)
		return l.Total
	}
	bodies := func(kept, dup *model.Job) { kept.DescriptionText, dup.DescriptionText = "", text }
	t.Run("control: one key", func(t *testing.T) {
		s := openTest(t)
		a := job("acme", "Hemşire", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, "a1")
		b := a
		bodies(&a, &b)
		for _, j := range []model.Job{b, a} {
			_, _, err := s.UpsertJobs(ctx, r59bDay1, []model.Job{j})
			r59bMust(t, err)
		}
		if n := find(s); n != 1 {
			t.Fatalf("found %d", n)
		}
	})
	t.Run("merged by the user", func(t *testing.T) {
		s, kept, dup := r59bPair(t, bodies)
		if n := find(s); n != 1 { // control: found through the copy
			t.Fatalf("before: found %d", n)
		}
		r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
		j, err := s.GetJob(ctx, kept)
		r59bMust(t, err)
		if n := find(s); j.DescriptionText != text || n != 1 {
			t.Errorf("after the merge the text is %q, the search for it finds %d jobs, want 1", j.DescriptionText, n)
		}
		r59bMust(t, s.UnmergeJob(ctx, dup))
		if j, err = s.GetJob(ctx, dup); err != nil || j.DescriptionText != text { // control: undone, nothing is lost
			t.Fatalf("%q %v", j.DescriptionText, err)
		}
	})
}

// The kept job's own posting is offline, the merged copy keeps the job open: its
// address must be that of a posting that is online.
func TestR59BKeptJobOpensAnOnlinePosting(t *testing.T) {
	online := func(t *testing.T, j model.Job) bool {
		for _, p := range j.Postings {
			if p.URL == j.URL {
				return p.Active
			}
		}
		t.Fatalf("%s is no posting of the job", j.URL)
		return false
	}
	s, kept, dup := r59bPair(t, nil)
	r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay1))
	j, err := s.GetJob(ctx, kept)
	r59bMust(t, err)
	if !online(t, j) || j.URL != "https://x/a1" { // control: both online, the job's own
		t.Fatalf("before: %s", j.URL)
	}
	_, err = s.ApplyFetch(ctx, "acme", r59bDay2, nil) // the board took it off
	r59bMust(t, err)
	j, err = s.GetJob(ctx, kept)
	r59bMust(t, err)
	if j.Closed { // control: the copy keeps it open (ST-9)
		t.Fatal("closed")
	}
	if !online(t, j) {
		t.Errorf("the open job leads to %s, which is offline; %d postings, one online", j.URL, len(j.Postings))
	}
}

// The undo gives every field back, and the city is found in the search meanwhile.
func TestR59BUnmergeGivesFieldsAndTextBack(t *testing.T) {
	s, kept, dup := r59bPair(t, func(kept, dup *model.Job) { kept.DescriptionText, dup.DescriptionText = "", "Hemodiyaliz" })
	r59bMust(t, s.SetUserField(ctx, dup, "remote", "remote"))
	r59bMust(t, s.SetUserField(ctx, dup, "city", "Bursa"))
	r59bMust(t, s.SetUserField(ctx, dup, "class_years", "3-4. sınıf"))
	r59bMust(t, s.SetUserField(ctx, kept, "seniority", "junior")) // the user's own stays
	r59bMust(t, s.SetUserField(ctx, dup, "seniority", "senior"))
	before, err := s.GetJob(ctx, kept)
	r59bMust(t, err)
	r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
	j, err := s.GetJob(ctx, kept)
	r59bMust(t, err)
	if j.Remote != "remote" || j.City != "Bursa" || j.Requirements.ClassYears != "3-4. sınıf" || j.Seniority != "junior" || j.DescriptionText != "Hemodiyaliz" {
		t.Fatalf("merged: %q %q %q %q %q", j.Remote, j.City, j.Requirements.ClassYears, j.Seniority, j.DescriptionText)
	}
	r59bMust(t, s.SetUserField(ctx, kept, "city", "İzmir")) // changed since: stays
	r59bMust(t, s.UnmergeJob(ctx, dup))
	j, err = s.GetJob(ctx, kept)
	r59bMust(t, err)
	if j.Remote != before.Remote || j.City != "İzmir" || j.Requirements.ClassYears != "" || j.Seniority != "junior" || j.DescriptionText != "" || j.FieldSrc["remote"] != "" {
		t.Errorf("after the undo: %q %q %q %q %q %v", j.Remote, j.City, j.Requirements.ClassYears, j.Seniority, j.DescriptionText, j.FieldSrc)
	}
	l, err := s.ListJobs(ctx, model.JobFilter{Query: "hemodiyaliz"}, model.Page{})
	r59bMust(t, err)
	if l.Total != 1 || l.Items[0].ID != dup {
		t.Errorf("the search finds %d jobs", l.Total)
	}
}
