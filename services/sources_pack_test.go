package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestIsTechProfile(t *testing.T) {
	if !isTechProfile([]string{"healthcare", "software"}) || isTechProfile([]string{"healthcare"}) || isTechProfile(nil) {
		t.Error("tech pack decision wrong")
	}
}

func TestAdjustCompanyOnlyWithoutOwnQueries(t *testing.T) {
	s := &SourceService{}
	s.Profile = func() (*profile.Profile, error) {
		p := &profile.Profile{}
		p.Preferences.TargetRoles = []string{"Hemşire"}
		p.Preferences.Cities = []string{"Ankara"}
		return p, nil
	}
	got := s.adjustCompany(context.Background(), model.Company{ATS: model.ATSKariyer})
	if len(got.Queries) != 1 || got.Queries[0] != "Hemşire Ankara" {
		t.Errorf("kariyer: %v", got.Queries)
	}
	got = s.adjustCompany(context.Background(), model.Company{ATS: model.ATSISKUR})
	if len(got.Queries) != 1 || got.Queries[0] != "Hemşire" {
		t.Errorf("iskur: %v", got.Queries)
	}
	got = s.adjustCompany(context.Background(), model.Company{ATS: model.ATSSecretCV})
	if len(got.Queries) != 2 || got.Queries[1] != "is-ilanlari/ankara-is-ilanlari" {
		t.Errorf("secretcv: %v", got.Queries)
	}
	own := model.Company{ATS: model.ATSKariyer, Queries: []string{"özel"}}
	if got := s.adjustCompany(context.Background(), own); got.Queries[0] != "özel" || len(got.Queries) != 1 {
		t.Errorf("user queries overwritten: %v", got.Queries)
	}
	if got := s.adjustCompany(context.Background(), model.Company{ATS: model.ATSLever}); len(got.Queries) != 0 {
		t.Errorf("non-platform changed: %v", got.Queries)
	}
}

func TestProgramsEnabledFollowsStudentMode(t *testing.T) {
	mk := func(stage string) *ProgramsService {
		return &ProgramsService{profile: func() (*profile.Profile, error) {
			p := &profile.Profile{}
			p.Preferences.CareerStage = stage
			return p, nil
		}}
	}
	if !mk("student").ProgramsEnabled() || !mk("new_grad").ProgramsEnabled() {
		t.Error("students must see programs")
	}
	if mk("experienced").ProgramsEnabled() {
		t.Error("experienced must not")
	}
	if !(&ProgramsService{}).ProgramsEnabled() {
		t.Error("no profile: keep enabled")
	}
}

func TestApplyPackDefaults(t *testing.T) {
	ctx := context.Background()
	st := openWatchStore(t)
	err := st.SyncCompanies(ctx, []model.Company{
		{Slug: "hackernews", Name: "HN", ATS: model.ATSHackerNews, Board: "feed"},
		{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed"},
		{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR, Board: "feed"},
		{Slug: "kariyerkapisi", Name: "Kariyer Kapısı", ATS: model.ATSKariyerKapisi, Board: "feed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	cats := []string{"healthcare"}
	s := NewSourceService(st, nil, nil)
	s.Profile = (func() (*profile.Profile, error) {
		p := &profile.Profile{}
		p.Preferences.RoleCategories = cats
		return p, nil
	})
	disabled := func() map[string]bool {
		l, _ := st.SourceStatuses(ctx)
		m := map[string]bool{}
		for _, x := range l {
			m[x.Company.Slug] = x.Company.Disabled
		}
		return m
	}
	// Existing database (jobs present): nothing is touched.
	if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{watchTestJob("acme", "X")}); err != nil {
		t.Fatal(err)
	}
	s.initPackSeeding(ctx)
	_ = s.ApplyPackDefaults(ctx)
	if d := disabled(); d["hackernews"] || d["remoteok"] {
		t.Fatalf("existing db must keep sources: %v", d)
	}
	// Fresh install: non-tech profile disables the pack, tech re-enables it,
	// a manual toggle is respected.
	_ = st.SetSetting(ctx, settingPackAuto, "1")
	_ = s.ApplyPackDefaults(ctx)
	// The kamu pack ("public") is grouping only: it stays on for everyone.
	if d := disabled(); !d["hackernews"] || !d["remoteok"] || d["iskur"] || d["kariyerkapisi"] {
		t.Fatalf("non-tech: %v", d)
	}
	if err := s.SetSourceEnabled(ctx, "remoteok", true); err != nil {
		t.Fatal(err)
	}
	cats = []string{"software"}
	_ = s.ApplyPackDefaults(ctx)
	if d := disabled(); d["hackernews"] || d["remoteok"] {
		t.Fatalf("tech: %v", d)
	}
	cats = []string{"legal"}
	_ = s.ApplyPackDefaults(ctx)
	if d := disabled(); !d["hackernews"] || d["remoteok"] {
		t.Fatalf("manual toggle ignored: %v", d)
	}
}
