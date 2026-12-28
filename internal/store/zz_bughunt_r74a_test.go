package store

import "testing"

// Round 74, reviewer A. Two merged copies have the same posting text. Undoing one of them
// leaves the text of the kept job as it was, but its score, package and preparation are
// marked as made from an older text.
func TestR74AUndoThatKeepsTheText(t *testing.T) {
	const other = "Completely different words about nursing shifts, wards, patients and night duty in Ankara."
	for _, c := range []struct {
		name, first, second string
		stale               bool
	}{
		{"both copies have the same text", r73aFull, r73aFull, false},
		{"control: the other copy has another text", r73aFull, other, true},
		{"control: no other copy", r73aFull, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := openTest(t)
			kept, a := r73aJob(t, s, 1, "email:linkedin", r73aAlert()), r73aJob(t, s, 2, "lever", c.first)
			r73aMerge(t, s, a, kept)
			if c.second != "" {
				r73aMerge(t, s, r73aJob(t, s, 3, "greenhouse", c.second), kept)
			}
			for _, q := range []string{
				`UPDATE jobs SET match_status = 'ranked', match_score = 40, match_profile = 'p1', matched_at = '2026-12-21T00:00:00Z' WHERE id = ?`,
				`INSERT INTO applications(job_id, created_at, updated_at) VALUES (?, '2026-12-21T00:00:00Z', '2026-12-21T00:00:00Z')`,
			} {
				if _, err := s.DB().Exec(q, kept); err != nil {
					t.Fatal(err)
				}
			}
			before := r73aText(t, s, kept)
			if err := s.UnmergeJob(t.Context(), a); err != nil {
				t.Fatal(err)
			}
			var score, pkg bool
			if err := s.DB().QueryRow(`SELECT match_profile = '', (SELECT posting_changed <> 0 FROM applications WHERE job_id = jobs.id) FROM jobs WHERE id = ?`, kept).Scan(&score, &pkg); err != nil {
				t.Fatal(err)
			}
			if score != c.stale || pkg != c.stale {
				t.Errorf("text changed: %v; marked as old: score %v, package %v, want %v", r73aText(t, s, kept) != before, score, pkg, c.stale)
			}
		})
	}
}
