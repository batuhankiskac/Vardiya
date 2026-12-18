package insights

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func cardJob(company, title string) model.Job {
	return model.Job{CanonicalKey: company + "|" + title, Source: model.ATSLever, SourceID: company + title, URL: "https://x/" + company + "/" + title,
		Title: title, Company: company, CompanySlug: company, City: "İstanbul", Language: "tr",
		EmploymentType: model.EmploymentInternship, Remote: model.RemoteOnsite, DescriptionText: "Go ve React.",
		Postings: []model.Posting{{Source: model.ATSLever, SourceID: company + title, URL: "https://x/" + company + "/" + title}}}
}

func seedCardJobs(t *testing.T, e *Engine, company string, titles ...string) map[string]int64 {
	t.Helper()
	jobs := make([]model.Job, 0, len(titles))
	for _, title := range titles {
		jobs = append(jobs, cardJob(company, title))
	}
	if _, err := e.Store.ApplyFetch(context.Background(), company, "2026-12-01T00:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, title := range titles {
		var id int64
		if err := e.Store.DB().QueryRow(`SELECT id FROM jobs WHERE title = ? AND company_slug = ?`, title, company).Scan(&id); err != nil {
			t.Fatal(err)
		}
		out[title] = id
	}
	return out
}

func TestCompanyCardProgressionHistory(t *testing.T) {
	ctx := context.Background()
	e := newEngine(t, &fakeRunner{})
	if err := e.Store.SyncCompanies(ctx, []model.Company{{Slug: "acme", Name: "Acme Robotics", Website: "https://acme.example",
		ATS: model.ATSLever, Board: "acme"}}); err != nil {
		t.Fatal(err)
	}
	ids := seedCardJobs(t, e, "acme", "A", "B", "C")
	seedCardJobs(t, e, "beta", "D")
	a, b := ids["A"], ids["B"]
	for _, st := range []model.UserState{model.StateSaved, model.StatePreparing, model.StateApplied, model.StateInterview} {
		if err := e.Store.SetUserState(ctx, a, st); err != nil {
			t.Fatal(err)
		}
	}
	for _, st := range []model.UserState{model.StateSaved, model.StateApplied, model.StateRejected} {
		if err := e.Store.SetUserState(ctx, b, st); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Store.SetCompanyNotes(ctx, "acme", "Mülakatta sistem tasarımı sordular."); err != nil {
		t.Fatal(err)
	}
	card, err := Company(ctx, e.Store, "acme")
	if err != nil {
		t.Fatal(err)
	}
	// Current snapshot is preserved for existing callers.
	if card.Name != "Acme Robotics" || card.Website != "https://acme.example" || len(card.Jobs) != 3 || card.Open != 3 {
		t.Fatalf("card basics = %+v", card)
	}
	if card.History.Interview != 1 || card.History.Rejected != 1 || card.History.Saved != 0 || card.History.Applied != 0 {
		t.Errorf("current history = %+v", card.History)
	}
	// Ever-reached counts include stages the jobs have moved past.
	wantReached := CompanyHistory{Saved: 2, Preparing: 1, Applied: 2, Interview: 1, Offer: 0, Rejected: 1}
	if card.Reached != wantReached {
		t.Errorf("reached = %+v, want %+v", card.Reached, wantReached)
	}
	wantOutcomes := CompanyOutcomes{Applied: 2, Interview: 1, Offer: 0, Rejected: 1}
	if card.Outcomes != wantOutcomes {
		t.Errorf("outcomes = %+v, want %+v", card.Outcomes, wantOutcomes)
	}
	if len(card.Transitions) != 7 {
		t.Fatalf("transitions = %d, want 7: %+v", len(card.Transitions), card.Transitions)
	}
	if card.Transitions[0].JobID != b || card.Transitions[0].JobTitle != "B" || card.Transitions[0].From != "applied" ||
		card.Transitions[0].To != "rejected" || card.Transitions[0].At == "" {
		t.Errorf("newest transition = %+v", card.Transitions[0])
	}
	if card.Notes != "Mülakatta sistem tasarımı sordular." || card.NotesUpdatedAt == "" {
		t.Errorf("notes = %q at %q", card.Notes, card.NotesUpdatedAt)
	}
	// A company without history returns non-nil empty slices.
	other, err := Company(ctx, e.Store, "nobody")
	if err != nil {
		t.Fatal(err)
	}
	if other.Transitions == nil || len(other.Transitions) != 0 || other.Jobs == nil {
		t.Errorf("empty card = %+v", other)
	}
}
