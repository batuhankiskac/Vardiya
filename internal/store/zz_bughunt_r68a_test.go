package store

import (
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 68, reviewer A. The user emptied the deadline of the kept job; a merge must not fill it.
func TestR68AMergeKeepsAnEmptiedDeadline(t *testing.T) {
	for _, c := range []struct {
		name           string
		chain, cleared bool
		offline        bool
		want           string
	}{
		{"control: direct, emptied", false, true, false, ""},
		{"control: chain, not emptied", true, false, true, r64aDay(10)},
		{"chain, emptied, all online", true, true, false, ""},
		{"chain, emptied, first copy offline", true, true, true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, k1, a := r59bPair(t, func(_, d *model.Job) { d.DeadlineAt = r64aDay(10) })
			k2 := r64aAdd(t, s, 2, "")
			if c.cleared {
				r59bMust(t, s.SetUserField(ctx, k2, "deadline", r64aDay(5)))
				r59bMust(t, s.SetUserField(ctx, k2, "deadline", ""))
			}
			if c.chain {
				r59bMust(t, s.MergeJobs(ctx, a, k1, r59bDay2))
				if c.offline {
					_, err := s.DB().Exec(`UPDATE job_sources SET active = 0 WHERE job_id = ?`, a)
					r59bMust(t, err)
				}
				r59bMust(t, s.MergeJobs(ctx, k1, k2, r59bDay2))
			} else {
				r59bMust(t, s.MergeJobs(ctx, a, k2, r59bDay2))
			}
			var src string
			r59bMust(t, s.DB().QueryRow(`SELECT `+deadlineSrc+` FROM jobs WHERE id = ?`, k2).Scan(&src))
			if got := r64aDeadline(t, s, k2); got != c.want || c.cleared && src != SrcUser {
				t.Errorf("deadline %q from %q, want %q", got, src, c.want)
			}
		})
	}
}

// One of the two language sentences is rewritten; the other still stands in the text.
func TestR68AOneLanguageRewritten(t *testing.T) {
	const en, de, head = "İyi derecede İngilizce bilen.", "Almanca C1 zorunludur.", "Hemşire arıyoruz. "
	for _, c := range []struct {
		name, text string
		want       bool // German is still a condition
	}{
		{"control: unchanged words", head + en + " " + de + " Servis var.", true},
		{"control: both sentences gone", head + "Servis var.", false},
		{"English sentence reworded, German kept", head + "İngilizce bilen. " + de, true},
	} {
		s := openTest(t)
		j := job("acme", "Hemşire", "Ankara", model.EmploymentUnknown, model.RemoteUnknown, "a1")
		j.DescriptionText = head + en + " " + de
		_, err := s.ApplyFetch(ctx, "acme", r59bDay1, []model.Job{j})
		r59bMust(t, err)
		var id int64
		r59bMust(t, s.DB().QueryRow(`SELECT id FROM jobs`).Scan(&id))
		// What pipeline.BuildPatch stores: all languages, the first quote.
		r59bMust(t, s.ApplyExtraction(ctx, id, Patch{Summary: "s", Requirements: model.Requirements{Languages: []string{"İngilizce (iyi)", "Almanca (C1)"}},
			Evidence: []model.Evidence{{Field: "languages", Quote: en}}}, r59bDay1))
		j.DescriptionText = c.text
		_, err = s.ApplyFetch(ctx, "acme", r59bDay2, []model.Job{j})
		r59bMust(t, err)
		g, err := s.GetJob(ctx, id)
		r59bMust(t, err)
		if got := slices.Contains(g.Requirements.Languages, "Almanca (C1)"); got != c.want {
			t.Errorf("%s: languages %q, German kept = %v, want %v", c.name, g.Requirements.Languages, got, c.want)
		}
	}
}
