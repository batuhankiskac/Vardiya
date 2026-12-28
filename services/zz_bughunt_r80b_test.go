package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r80Board struct{ jobs []sources.RawJob }

func (b *r80Board) ATS() model.ATS { return model.ATSGreenhouse }
func (b *r80Board) Fetch(context.Context, sources.Doer, sources.Request) (sources.Result, error) {
	return sources.Result{Jobs: b.jobs}, nil
}

func r80Open(t *testing.T) (*store.Store, *SourceService, *InsightsService) {
	st, err := store.Open(t.TempDir() + "/s.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	b := &r80Board{jobs: []sources.RawJob{{SourceID: "1", Title: "Nurse", URL: "https://example.org/1", LocationText: "Berlin", DescriptionHTML: "<p>We look for a nurse on our ward.</p>"}}}
	c := collect.New(st, sources.Registry{model.ATSGreenhouse: b}, collect.Options{Client: nil})
	return st, NewSourceService(st, c, nil), &InsightsService{store: st}
}

func r80Add(t *testing.T, s *SourceService, name string) {
	t.Helper()
	slug, err := s.AddCompany(t.Context(), name, model.ATSGreenhouse, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.collector.FetchCompanies(t.Context(), slug); err != nil {
		t.Fatal(err)
	}
}

// The name of an added company cannot be changed, so a typo is put right by removing it
// and adding it again. The job is the same one; the note on its employer is gone from the
// card, and the watchlist entry finds nothing any more.
func TestR80BNotesAfterACompanyIsAddedAgain(t *testing.T) {
	for _, c := range []struct{ name, first, second string }{
		{"control: the same name", "Acme", "Acme"},
		{"control: only the case and spaces", "Acme Clinic", "ACME  clinic"},
		{"a corrected name", "Acmee", "Acme"},
		{"no name at first", "", "Acme Clinics"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			st, s, in := r80Open(t)
			r80Add(t, s, c.first)
			card, err := in.CompanyCardForJob(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if err := in.SaveCompanyNotes(ctx, card.Slug, "Ask for Ms Kaya"); err != nil {
				t.Fatal(err)
			}
			if err := s.WatchCompany(ctx, card.Slug, card.Name); err != nil {
				t.Fatal(err)
			}
			if err := s.RemoveCompany(ctx, "u-acme"); err != nil {
				t.Fatal(err)
			}
			if card, _ = in.CompanyCardForJob(ctx, 1); card.Notes == "" {
				t.Error("the note is gone with the source")
			}
			r80Add(t, s, c.second)
			card, err = in.CompanyCardForJob(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if card.Notes != "Ask for Ms Kaya" {
				t.Errorf("card %q (%s) has the note %q", card.Name, card.Slug, card.Notes)
			}
			w, err := st.ListWatchedCompanies(ctx)
			if err != nil || len(w) != 1 || w[0].OpenJobs != 1 {
				t.Errorf("watchlist: %+v %v", w, err)
			}
		})
	}
}

// Two sources spell one employer differently; the app itself calls their jobs duplicates.
// After the merge no job is left under the spelling the note was written for.
func TestR80BNotesOfAMergedSpelling(t *testing.T) {
	for _, c := range []struct{ name, dup, kept string }{
		{"control: one spelling", "Acme", "ACME"},
		{"with its legal form", "Acme", "Acme A.Ş."},
		{"without its legal form", "Acme GmbH", "Acme"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			st, _, in := r80Open(t)
			for i, name := range []string{c.kept, c.dup} {
				src := []model.ATS{model.ATSSecretCV, model.ATSKariyer}[i]
				j := model.Job{CanonicalKey: name + string(src) + "|nurse", Source: src, SourceID: "1", URL: "https://example.org/" + string(src), Title: "Intensive Care Nurse", Company: name,
					CompanySlug: string(src), City: "İstanbul", Country: "TR", DescriptionText: "We look for a nurse on our ward in the hospital."}
				if _, _, err := st.UpsertJobs(ctx, "2026-12-20T10:00:00Z", []model.Job{j}); err != nil {
					t.Fatal(err)
				}
			}
			dup, err := in.CompanyCardForJob(ctx, 2)
			if err != nil || dup.Name != c.dup {
				t.Fatal(dup, err)
			}
			if err := in.SaveCompanyNotes(ctx, dup.Slug, "Ask for Ms Kaya"); err != nil {
				t.Fatal(err)
			}
			q := NewQualityService(st)
			if _, err := q.Rescan(ctx); err != nil {
				t.Fatal(err)
			}
			d, err := st.Duplicates(ctx, 1)
			if err != nil || len(d.Others) != 1 {
				t.Fatalf("the app offers no merge: %+v %v", d, err)
			}
			if err := st.MergeJobs(ctx, 2, 1, "2026-12-21T10:00:00Z"); err != nil {
				t.Logf("refused: %v", err) // also a way out
				return
			}
			card, err := in.CompanyCardForJob(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if card.Notes != "Ask for Ms Kaya" && card.MergedNotes != "Acme: Ask for Ms Kaya" && card.MergedNotes != "Acme GmbH: Ask for Ms Kaya" {
				t.Errorf("the card of the kept job (%s) has no note", card.Slug)
			}
		})
	}
}
