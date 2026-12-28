package store

import (
	"context"
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

const r73aFull = "Our clinic looks for a data intern. You write SQL reports, clean records and present results every week."

func r73aAlert() string {
	return "Data Intern\nInitech\n\n" + i18n.T(i18n.EN, "emailimport.fromAlert", "")
}

func r73aJob(t *testing.T, s *Store, n int, source, text string) int64 {
	t.Helper()
	k := fmt.Sprint(n)
	ids, _, err := s.UpsertJobs(t.Context(), "2026-12-01T00:00:00Z", []model.Job{{CanonicalKey: "initech|data intern|" + k, Source: model.ATS(source), SourceID: k, URL: "https://x.example/" + k,
		Title: "Data Intern", Company: "Initech", CompanySlug: "initech", DescriptionText: text,
		Postings: []model.Posting{{Source: model.ATS(source), SourceID: k, URL: "https://x.example/" + k}}}})
	if err != nil {
		t.Fatal(err)
	}
	return ids[0]
}

func r73aText(t *testing.T, s *Store, id int64) string {
	t.Helper()
	j, err := s.GetJob(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return j.DescriptionText
}

func r73aMerge(t *testing.T, s *Store, dup, kept int64) {
	t.Helper()
	if err := s.MergeJobs(t.Context(), dup, kept, "2026-12-20T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
}

// Left over from R72B-3: with a second alert copy the kept job stays with the line of an
// alert mail although a merged copy has the posting.
func TestR73AFullTextBesideTwoAlerts(t *testing.T) {
	const email = "email:linkedin"
	t.Run("kept job without a text took that of an alert first", func(t *testing.T) {
		s := openTest(t)
		kept, alert, full := r73aJob(t, s, 1, "kariyer", ""), r73aJob(t, s, 2, email, r73aAlert()), r73aJob(t, s, 3, "lever", r73aFull)
		r73aMerge(t, s, alert, kept)
		r73aMerge(t, s, full, kept)
		if got := r73aText(t, s, kept); got != r73aFull {
			t.Errorf("text %q", got)
		}
	})
	for _, c := range []struct {
		name string
		mid  string // text of the copy with the lower number
	}{{"undo: the next copy is an alert", r73aAlert()}, {"control: the next copy has the posting", r73aFull}} {
		t.Run(c.name, func(t *testing.T) {
			s := openTest(t)
			kept, mid, full, first := r73aJob(t, s, 1, email, r73aAlert()), r73aJob(t, s, 2, email, c.mid), r73aJob(t, s, 3, "lever", r73aFull), r73aJob(t, s, 4, "greenhouse", r73aFull+" Apply now.")
			r73aMerge(t, s, first, kept)
			r73aMerge(t, s, mid, kept)
			r73aMerge(t, s, full, kept)
			if err := s.UnmergeJob(context.Background(), first); err != nil {
				t.Fatal(err)
			}
			if got := r73aText(t, s, kept); got != r73aFull {
				t.Errorf("text %q", got)
			}
		})
	}
	t.Run("control: one alert, one posting, and the undo", func(t *testing.T) {
		s := openTest(t)
		kept, full := r73aJob(t, s, 1, email, r73aAlert()), r73aJob(t, s, 2, "lever", r73aFull)
		r73aMerge(t, s, full, kept)
		if got := r73aText(t, s, kept); got != r73aFull {
			t.Errorf("text %q", got)
		}
		if err := s.UnmergeJob(context.Background(), full); err != nil {
			t.Fatal(err)
		}
		if got := r73aText(t, s, kept); got != r73aAlert() {
			t.Errorf("text after the undo %q", got)
		}
	})
}

// A merge that replaces the text leaves the score, the package and the preparation made
// from the alert line as current. The same change by a refresh marks all three.
func TestR73AMergedTextMarksScoreAndPackage(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(t *testing.T, s *Store, id int64)
		stale  bool
	}{
		{"merge", func(t *testing.T, s *Store, id int64) { r73aMerge(t, s, r73aJob(t, s, 2, "lever", r73aFull), id) }, true},
		{"control: refresh of the same posting", func(t *testing.T, s *Store, id int64) { r73aJob(t, s, 1, "email:linkedin", r73aFull) }, true},
		{"control: merge of another alert", func(t *testing.T, s *Store, id int64) {
			r73aMerge(t, s, r73aJob(t, s, 2, "email:indeed", r73aAlert()), id)
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := openTest(t)
			id := r73aJob(t, s, 1, "email:linkedin", r73aAlert())
			for _, q := range []string{
				`UPDATE jobs SET match_status = 'ranked', match_score = 40, match_profile = 'p1', matched_at = '2026-12-02T00:00:00Z' WHERE id = ?`,
				`INSERT INTO applications(job_id, created_at, updated_at) VALUES (?, '2026-12-02T00:00:00Z', '2026-12-02T00:00:00Z')`,
				`INSERT INTO interview_prep(job_id, data, profile_version, created_at, updated_at) VALUES (?, '{}', 'p1', '2026-12-02T00:00:00Z', '2026-12-02T00:00:00Z')`,
			} {
				if _, err := s.DB().Exec(q, id); err != nil {
					t.Fatal(err)
				}
			}
			c.change(t, s, id)
			var score, pkg, prep bool
			if err := s.DB().QueryRow(`SELECT match_profile = '', (SELECT posting_changed <> 0 FROM applications WHERE job_id = jobs.id),
				(SELECT posting_changed <> 0 FROM interview_prep WHERE job_id = jobs.id) FROM jobs WHERE id = ?`, id).Scan(&score, &pkg, &prep); err != nil {
				t.Fatal(err)
			}
			if score != c.stale || pkg != c.stale || prep != c.stale {
				t.Errorf("marked as old: score %v, package %v, preparation %v, want %v", score, pkg, prep, c.stale)
			}
		})
	}
}
