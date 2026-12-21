package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// Watching an employer from a Kariyer.net posting: the job's companySlug is
// the feed ("kariyer"), which is what the Follow button sends.
func TestBughuntR10BWatchEmployerOfFeedJob(t *testing.T) {
	ctx := context.Background()
	st := openWatchStore(t)
	svc := NewSourceService(st, nil, nil)
	feed := model.Company{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer}
	add := func(id, employer, title, seen string) model.Job {
		ids, _, err := st.UpsertJobs(ctx, seen, []model.Job{collect.Normalize(feed, sources.RawJob{SourceID: id, Title: title, Company: employer, URL: "https://example.com/" + id})})
		if err != nil {
			t.Fatal(err)
		}
		j, err := st.GetJob(ctx, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	acme := add("1", "Acme", "Accountant", "2026-12-10T00:00:00Z")
	if err := svc.WatchCompany(ctx, acme.CompanySlug, acme.Company); err != nil {
		t.Fatal(err)
	}
	add("2", "Beta Hastanesi", "Nurse", "2026-12-12T00:00:00Z")
	var got []string
	svc.Notify = func(_, title, body string) error { got = append(got, title+" / "+body); return nil }
	svc.notifyWatchedJobs(ctx, "2026-12-11T00:00:00Z")
	if len(got) != 0 {
		t.Errorf("only Acme is watched, but a posting of another employer was announced: %q", got)
	}
}

func TestBughuntR10BEnglishTexts(t *testing.T) {
	ctx := context.Background()
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.EN)
	st := openWatchStore(t)
	svc := NewSourceService(st, nil, nil)
	if err := svc.WatchCompany(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-12T00:00:00Z", []model.Job{watchTestJob("acme", "Nurse")}); err != nil {
		t.Fatal(err)
	}
	svc.Notify = func(_, title, _ string) error {
		if strings.Contains(title, "Yeni ilan") {
			t.Errorf("English UI, notification title %q", title)
		}
		return nil
	}
	svc.notifyWatchedJobs(ctx, "2026-12-11T00:00:00Z")

	now := time.Now()
	repo := &programs.Repo{DB: st.DB()}
	id, err := repo.Add(ctx, programs.Program{Key: "p", Company: "Globex", Name: "Summer", Type: programs.TypeSummer, Source: programs.SourceUser, StartMonth: int(now.Month()), EndMonth: int(now.Month())}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Track(ctx, id, 14, now); err != nil {
		t.Fatal(err)
	}
	evs, err := NewTrackerService(st).calendarEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if strings.Contains(e.Description, "tahmini") {
			t.Errorf("English UI, calendar description %q", e.Description)
		}
	}
}

// Notes written for one feed employer appear on the card of every other one.
func TestBughuntR10BCompanyNotesOfFeedJobs(t *testing.T) {
	ctx := context.Background()
	st := openWatchStore(t)
	feed := model.Company{Slug: "kariyer", Name: "Kariyer.net", ATS: model.ATSKariyer}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{
		collect.Normalize(feed, sources.RawJob{SourceID: "1", Title: "Accountant", Company: "Acme", URL: "https://example.com/1"}),
		collect.Normalize(feed, sources.RawJob{SourceID: "2", Title: "Nurse", Company: "Beta Hastanesi", URL: "https://example.com/2"})})
	if err != nil {
		t.Fatal(err)
	}
	s := NewInsightsService(nil, nil, st)
	a, err := s.CompanyCardForJob(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCompanyNotes(ctx, a.Slug, "Acme: bad interview"); err != nil {
		t.Fatal(err)
	}
	b, err := s.CompanyCardForJob(ctx, ids[1])
	if err != nil {
		t.Fatal(err)
	}
	if b.Notes != "" || len(b.Jobs) != 1 {
		t.Errorf("card of Beta Hastanesi: name %q, notes %q, %d jobs", b.Name, b.Notes, len(b.Jobs))
	}
}
