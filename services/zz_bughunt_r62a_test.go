package services

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/insights"
	"github.com/batuhankiskac/vardiya/internal/interview"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A YAML source for the feed of one employer (docs/SOURCES.md: defaults.company) names
// that employer in every posting. EmployerKey takes it for a source that hides the
// employer when the source has the employer's name.
func TestR62AFeedOfOneEmployer(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct{ name, source, company string }{
		{"control: the source has a name of its own", "Acme Jobs RSS", "Acme"},
		{"the source is named after the employer", "Acme", "Acme"},
	} {
		t.Run(c.name, func(t *testing.T) {
			feed := model.Company{Slug: "x-acme", Name: c.source, ATS: model.ATS("x-acme")}
			st := openWatchStore(t)
			if err := st.SyncCompanies(ctx, []model.Company{feed}); err != nil {
				t.Fatal(err)
			}
			p := r61bProfile()
			run := &r61bRunner{}
			load := func() (*profile.Profile, error) { return p, nil }
			s := NewInsightsService(&insights.Engine{Store: st, Profile: load}, &interview.Engine{Store: st, Profile: load, LLM: run}, st)
			r61bAdd(t, st, feed, sources.RawJob{SourceID: "1", Title: "Garson", Company: c.company, LocationText: "İzmir"})
			b := r61bAdd(t, st, feed, sources.RawJob{SourceID: "2", Title: "Kaynakçı", Company: c.company, LocationText: "Bursa"})
			if err := st.SetCompanyNotes(ctx, "acme", "Sahibi Ayşe Hanım"); err != nil { // written before the update
				t.Fatal(err)
			}
			card, err := s.CompanyCardForJob(ctx, b.ID)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = s.GenerateInterview(ctx, b.ID, false, "tr")
			if len(card.Jobs) != 2 {
				t.Errorf("the card of Acme lists %d of its 2 jobs", len(card.Jobs))
			}
			if card.Notes == "" {
				t.Errorf("the note about Acme is not the note of the card any more (source note: %q)", card.SourceNotes)
			}
			if !strings.Contains(run.prompt, "Ayşe Hanım") {
				t.Error("the note about Acme is not in the interview prompt")
			}
		})
	}
}

// The note on the card of a job whose source hides the employer belongs to the job.
// MergeJobs refuses a copy with notes of the user, but not one with such a note.
func TestR62ANoteOfAHiddenEmployerAfterAMerge(t *testing.T) {
	ctx := context.Background()
	iskur := model.Company{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR}
	kariyer := model.Company{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer}
	for _, c := range []struct {
		name string
		feed model.Company
		org  string
	}{
		{"control: a source that names the employer", kariyer, "Lokanta A"},
		{"İŞKUR", iskur, "İŞKUR"},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := openWatchStore(t)
			s := NewInsightsService(&insights.Engine{Store: st}, &interview.Engine{Store: st}, st)
			a := r61bAdd(t, st, c.feed, sources.RawJob{SourceID: "1", Title: "Garson", Company: c.org, LocationText: "İzmir"})
			b := r61bAdd(t, st, c.feed, sources.RawJob{SourceID: "2", Title: "Garson (İzmir)", Company: c.org, LocationText: "İzmir"})
			card, err := s.CompanyCardForJob(ctx, a.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.SaveCompanyNotes(ctx, card.Slug, "Sahibi Ayşe Hanım, 0232 000 00 00"); err != nil {
				t.Fatal(err)
			}
			if err := st.MergeJobs(ctx, a.ID, b.ID, "2026-12-21T00:00:00Z"); err != nil {
				return // refused: nothing is lost
			}
			kept, err := s.CompanyCardForJob(ctx, b.ID)
			if err != nil {
				t.Fatal(err)
			}
			if kept.Notes+kept.SourceNotes == "" {
				t.Error("the note the user wrote is on no card any more")
			}
		})
	}
}
