package profile

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
)

// now is fixed so derived career stages and experience years are stable.
var genNow = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

func loadExample(t *testing.T, name string) *Profile {
	t.Helper()
	text, ok := docs.Example(name)
	if !ok {
		t.Fatalf("example %q missing", name)
	}
	p, err := Parse(text)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return p
}

func TestAllExamplesValidate(t *testing.T) {
	names := docs.ExampleNames()
	for _, want := range []string{"student", "nurse", "accountant"} {
		if !slices.Contains(names, want) {
			t.Fatalf("ExampleNames() = %v, missing %q", names, want)
		}
	}
	for _, n := range names {
		p := loadExample(t, n)
		if issues := Validate(p); HasErrors(issues) {
			t.Errorf("%s: %+v", n, issues)
		}
		if p.Empty() {
			t.Errorf("%s: empty", n)
		}
		// Round trip keeps every fact.
		text, err := Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		q, err := Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		if len(Facts(q)) != len(Facts(p)) {
			t.Errorf("%s: round trip changed facts", n)
		}
	}
	if _, ok := docs.Example("nope"); ok {
		t.Error("unknown example must not resolve")
	}
}

func TestValidateNewFields(t *testing.T) {
	p := New()
	p.Basics.Name = "X"
	p.Experience = []Experience{{Company: "A", Role: "Çırak", Type: "apprenticeship"}, {Company: "B", Role: "Garson", Type: "seasonal"}, {Company: "C", Role: "Usta", Type: "self_employed"}}
	p.Licences = []Licence{{Name: "Sürücü belgesi", Class: "B", Date: "2019-05", Expires: "2029"}}
	p.Preferences.CareerStage = StageCareerChange
	p.Preferences.SeniorityLevels = []string{"junior", "mid"}
	Normalize(p)
	if issues := Validate(p); HasErrors(issues) {
		t.Fatalf("valid profile rejected: %+v", issues)
	}
	bad := []struct {
		name string
		mod  func(p *Profile)
		path string
	}{
		{"stage", func(p *Profile) { p.Preferences.CareerStage = "retired" }, "preferences.career_stage"},
		{"seniority", func(p *Profile) { p.Preferences.SeniorityLevels = []string{"ninja"} }, "preferences.seniority_levels"},
		{"licence day", func(p *Profile) { p.Licences[0].Date = "2019-05-01" }, "licences[0].date"},
		{"licence expiry before issue", func(p *Profile) { p.Licences[0].Expires = "2018" }, "licences[0].expires"},
		{"licence name", func(p *Profile) { p.Licences[0].Name = "" }, "licences[0].name"},
		{"exp type", func(p *Profile) { p.Experience[0].Type = "slave" }, "experience[0].type"},
	}
	for _, c := range bad {
		q := *p
		q.Licences = append([]Licence{}, p.Licences...)
		q.Experience = append([]Experience{}, p.Experience...)
		q.Preferences.SeniorityLevels = append([]string{}, p.Preferences.SeniorityLevels...)
		c.mod(&q)
		found := false
		for _, i := range Validate(&q) {
			if i.Path == c.path && i.Severity == SevError {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: want error at %s, got %+v", c.name, c.path, Validate(&q))
		}
	}
}

func TestLegacyBusinessCategoryExpands(t *testing.T) {
	p, err := Parse("schema_version: 1\npreferences:\n  role_categories: [software, business, sales-marketing]\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"software", "finance-accounting", "sales-marketing", "hr-admin", "operations-logistics", "customer-service", "legal"}
	if !slices.Equal(p.Preferences.RoleCategories, want) {
		t.Fatalf("got %v, want %v", p.Preferences.RoleCategories, want)
	}
	for _, i := range Validate(p) {
		if i.Path == "preferences.role_categories" {
			t.Errorf("expanded categories must validate: %+v", i)
		}
	}
}

func TestLicenceAndSummaryAreFacts(t *testing.T) {
	p := loadExample(t, "nurse")
	ids := FactIDs(p)
	for _, id := range []string{SummaryFactID, "lic.hemsirelik", "lic.surucu"} {
		if !ids[id] {
			t.Errorf("fact %s missing", id)
		}
	}
	for _, f := range Facts(p) {
		if f.ID == "lic.surucu" && (!strings.Contains(f.Text, "B") || f.Kind != "licence") {
			t.Errorf("licence fact: %+v", f)
		}
	}
	// Licence names are translatable labels.
	var found bool
	for _, l := range Labels(p) {
		if l.Item == "lic.surucu" && l.EN == "Driving licence" {
			found = true
		}
	}
	if !found {
		t.Error("licence label missing from Labels")
	}
}

func TestPromptTextByStage(t *testing.T) {
	nurse := PromptText(loadExample(t, "nurse"), genNow)
	for _, want := range []string{"Career stage: experienced", "Total work experience ≈ 10.5 years", "current role: Yoğun Bakım Hemşiresi at Örnek Şehir Hastanesi", "LICENCES", "[lic.surucu]", "Willing to: work shifts", "SUMMARY"} {
		if !strings.Contains(nurse, want) {
			t.Errorf("nurse prompt lacks %q\n%s", want, nurse)
		}
	}
	for _, bad := range []string{"class year", "mandatory internship"} {
		if strings.Contains(nurse, bad) {
			t.Errorf("nurse prompt must not contain %q", bad)
		}
	}
	// Experience comes before education for an experienced person.
	if strings.Index(nurse, "EXPERIENCE") > strings.Index(nurse, "EDUCATION") {
		t.Error("experience must come first outside student mode")
	}

	student := PromptText(loadExample(t, "student"), genNow)
	for _, want := range []string{"Career stage: student", "class year", "mandatory internship"} {
		if !strings.Contains(student, want) {
			t.Errorf("student prompt lacks %q\n%s", want, student)
		}
	}
	if strings.Index(student, "EDUCATION") > strings.Index(student, "EXPERIENCE") {
		t.Error("education must come first in student mode")
	}
}

func TestExperienceYearsMergesOverlaps(t *testing.T) {
	p := New()
	p.Experience = []Experience{
		{Company: "A", Role: "x", Type: "full_time", Start: "2020-01", End: "2021-12"},
		{Company: "B", Role: "y", Type: "part_time", Start: "2021-01", End: "2022-12"}, // overlaps 2021
		{Company: "C", Role: "z", Type: "volunteer", Start: "2010-01", End: "2019-12"}, // not counted
	}
	if y := ExperienceYears(p, genNow); y != 3 {
		t.Fatalf("ExperienceYears = %v, want 3", y)
	}
}
