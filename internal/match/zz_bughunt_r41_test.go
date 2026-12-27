package match

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func skillProfile(names ...string) *profile.Profile {
	p := profile.New()
	g := profile.SkillGroup{Name: "s"}
	for _, n := range names {
		g.Items = append(g.Items, profile.Skill{ID: "skill." + n, Name: n})
	}
	p.Skills = []profile.SkillGroup{g}
	return p
}

// A: ordinary words are reported as profile skills the posting mentions.
func TestHunt41FalseSkills(t *testing.T) {
	for skill, text := range map[string]string{
		"Excel":      "Excellent communication with patients.",
		"Scala":      "You design scalable services.",
		"Salesforce": "You will grow our sales in the region.",
		"Access":     "You have access to a company car.",
		"R":          "Join our R&D centre.",
		"C":          "You report to C level managers.",
		"Go":         "We go above and beyond for guests.",
	} {
		if _, got := LocalFit(skillProfile(skill), model.Job{Title: "x", DescriptionText: text}); len(got) != 0 {
			t.Errorf("%q: skills %v from %q", skill, got, text)
		}
	}
}

// B: a licence of another class counts as the user's.
func TestHunt41LicenceClass(t *testing.T) {
	p := profile.New()
	p.Licences = []profile.Licence{{ID: "lic.b", Name: "B Sınıfı Ehliyet"}}
	_, got := LocalFit(p, model.Job{Title: "Tır Şoförü", DescriptionText: "E sınıfı ehliyet şarttır."})
	if len(got) != 0 {
		t.Errorf("skills %v, the posting asks for class E", got)
	}
}

// C: ".NET" is not found in "ASP.NET".
func TestHunt41DotNet(t *testing.T) {
	if _, got := LocalFit(skillProfile(".NET"), model.Job{Title: "x", DescriptionText: "ASP.NET Core ile web servisleri."}); len(got) != 1 {
		t.Errorf("skills %v, want .NET", got)
	}
}

// D: the everyday Turkish form of "engineer" does not match the English title.
func TestHunt41Muhendisi(t *testing.T) {
	p := profile.New()
	p.Preferences.TargetRoles = []string{"Yazılım Mühendisi"}
	tr := profile.New()
	tr.Preferences.TargetRoles = []string{"Yazılım Mühendis"}
	j := model.Job{Title: "Software Engineer", RoleCategory: "software"}
	a, _ := LocalFit(p, j)
	b, _ := LocalFit(tr, j)
	if a != b {
		t.Errorf("Mühendisi = %d, Mühendis = %d", a, b)
	}
}

// E: without a provider "match again" leaves a ranked result stale for good.
func TestHunt41StaleForever(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{{CanonicalKey: "a|1", Source: model.ATSLever, SourceID: "1", URL: "https://x.test/1", Title: "Dev", Company: "A", DescriptionText: "Go services"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveMatch(ctx, ids[0], store.MatchRecord{Status: model.MatchRanked, Score: 80, Profile: "old", At: "2026-12-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	p := skillProfile("Docker")
	e := NewEngine(st, nil, func() (*profile.Profile, error) { return p, nil })
	stale, _ := st.StaleMatchIDs(ctx, false, 100)
	res, err := e.Execute(ctx, RunRequest{IDs: stale})
	if err != nil {
		t.Fatal(err)
	}
	_, n, _ := st.MatchCounts(ctx, false)
	if n != 0 {
		t.Errorf("stale = %d after match again (%+v)", n, res)
	}
}

// F: the estimate run removes a posting without text from Today's suggestions.
func TestHunt41NoTextVanishes(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{{CanonicalKey: "a|1", Source: model.ATSLever, SourceID: "1", URL: "https://x.test/1", Title: "Hemşire", Company: "A", RoleCategory: "healthcare"}})
	if err != nil {
		t.Fatal(err)
	}
	p := nurse()
	e := NewEngine(st, nil, func() (*profile.Profile, error) { return p, nil })
	_, _, before, err := Unscored(ctx, st, p, 50, true, e.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Execute(ctx, RunRequest{IDs: ids}); err != nil {
		t.Fatal(err)
	}
	_, _, after, _ := Unscored(ctx, st, p, 50, true, e.Now())
	list, _ := st.ListJobs(ctx, model.JobFilter{MinScore: 50}, model.Page{})
	if len(after) != len(before) {
		t.Errorf("suggestions %d before, %d after; inbox still lists %d at >=50", len(before), len(after), list.Total)
	}
}
