package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r11dJob(src model.ATS, slug, id, key, title string) model.Job {
	return model.Job{CanonicalKey: key, Source: src, SourceID: id, URL: "https://" + slug + "/" + id, Title: title, Company: "Acme", CompanySlug: slug}
}

// An employer renames posting 1 on a platform to the title of posting 2: the
// job posting 1 stood for is gone and must not stay open for ever.
func TestBughuntR11DRenamedFeedPostingClosesOldJob(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	cook, waiter := r11dJob(model.ATSKariyer, "kariyer", "1", "acme|cook|izmir", "Cook"), r11dJob(model.ATSKariyer, "kariyer", "2", "acme|waiter|izmir", "Waiter")
	ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{cook, waiter})
	if err != nil {
		t.Fatal(err)
	}
	renamed := r11dJob(model.ATSKariyer, "kariyer", "1", "acme|waiter|izmir", "Waiter")
	if _, _, err := st.UpsertJobs(ctx, "2026-12-11T00:00:00Z", []model.Job{renamed, waiter}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ExpireStale(ctx, model.ATSKariyer, "kariyer", "2026-12-10T12:00:00Z", "2026-12-10T12:00:00Z", "2026-12-10T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, ids[0]); !j.Closed {
		t.Error("the job without any posting is still open")
	}
	if j, _ := st.GetJob(ctx, ids[1]); j.Closed {
		t.Error("the other job was closed")
	}
}

// A job first seen on one board and listed by another one closes when the
// second board drops it.
func TestBughuntR11DSecondBoardCloses(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	must := func(slug, at string, js ...model.Job) {
		t.Helper()
		if _, err := st.ApplyFetch(ctx, slug, at, js); err != nil {
			t.Fatal(err)
		}
	}
	must("acme", "2026-12-10T00:00:00Z", r11dJob(model.ATSGreenhouse, "acme", "1", "acme|cook|izmir", "Cook"))
	must("acme-tr", "2026-12-11T00:00:00Z", r11dJob(model.ATSLever, "acme-tr", "7", "acme|cook|izmir", "Cook"))
	must("acme", "2026-12-12T00:00:00Z")
	must("acme-tr", "2026-12-13T00:00:00Z")
	if j, _ := st.GetJob(ctx, 1); !j.Closed {
		t.Error("no board lists the job, but it is open")
	}
}

// İŞKUR rows from before the posting number was part of the key: the applied
// job stays with the posting it shows; the other postings become own jobs.
func TestBughuntR11DIskurKeyMigration(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	old := r11dJob(model.ATSISKUR, "iskur", "1", "iskur|garson|izmir", "Garson")
	old.Postings = []model.Posting{{Source: model.ATSISKUR, SourceID: "1", URL: old.URL}, {Source: model.ATSISKUR, SourceID: "2", URL: "https://iskur/2"}}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{old})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StateApplied); err != nil {
		t.Fatal(err)
	}
	b, err := migrationFS.ReadFile("migrations/1232_employer_names.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.ExecContext(ctx, string(b)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-11T00:00:00Z", []model.Job{r11dJob(model.ATSISKUR, "iskur", "1", "iskur|garson|izmir|1", "Garson"),
		r11dJob(model.ATSISKUR, "iskur", "2", "iskur|garson|izmir|2", "Garson")}); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, ids[0]); j.SourceID != "1" || j.UserState != model.StateApplied || len(j.Postings) != 1 {
		t.Errorf("applied job: posting %s, state %s, %d postings", j.SourceID, j.UserState, len(j.Postings))
	}
}

// Notes and watchlist entries of board, link and e-mail jobs move to the
// employer's name.
func TestBughuntR11DEmployerNameMigration(t *testing.T) {
	ctx := context.Background()
	st := r9bStore(t)
	j := r11dJob(model.ATSManual, "manual-dream-games", "1", "dream games|a|", "A")
	j.Company = "Dream Games"
	if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	b, _ := migrationFS.ReadFile("migrations/1232_employer_names.sql")
	for _, q := range []string{`INSERT INTO watched_companies(company_slug, company_name) VALUES ('manual-dream-games', 'Dream Games')`,
		`INSERT INTO company_notes(company_slug, notes, updated_at) VALUES ('manual-dream-games', 'called', '')`, string(b)} {
		if _, err := st.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := st.GetJob(ctx, 1)
	n, _ := st.CompanyNotes(ctx, got.EmployerSlug)
	if w, _ := st.IsWatchedCompany(ctx, got.EmployerSlug); !w || n != "called" {
		t.Errorf("%q: watched %v, notes %q", got.EmployerSlug, w, n)
	}
}
