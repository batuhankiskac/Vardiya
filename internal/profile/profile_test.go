package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
)

func example(t *testing.T) *Profile {
	t.Helper()
	p, err := Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExampleValidates(t *testing.T) {
	p := example(t)
	if issues := Validate(p); HasErrors(issues) {
		t.Fatalf("example has errors: %+v", issues)
	}
	if p.Empty() {
		t.Fatal("example empty")
	}
}

func TestYAMLRoundTrip(t *testing.T) {
	p := example(t)
	text, err := Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	q, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	if MatchVersion(p) != MatchVersion(q) {
		t.Fatal("round trip changed the profile")
	}
	if q.Projects[0].Bullets[1].ID != "proj.webserv.b2" {
		t.Fatalf("id lost: %+v", q.Projects[0].Bullets)
	}
	t2, _ := Marshal(q)
	if t2 != text {
		t.Fatal("marshal is not stable")
	}
}

func TestUnknownKeyRejected(t *testing.T) {
	if _, err := Parse("basics:\n  name: A\n  emial: x\n"); err == nil {
		t.Fatal("typo key must be rejected")
	}
}

func TestIDAssignmentIsStable(t *testing.T) {
	p := &Profile{Projects: []Project{{Name: "WebServ", Bullets: []Bullet{{Text: "a"}, {Text: "b"}}}, {Name: "WebServ 2"}}}
	Normalize(p)
	if p.Projects[0].ID != "proj.webserv" || p.Projects[1].ID != "proj.webserv-2" {
		t.Fatalf("ids: %s %s", p.Projects[0].ID, p.Projects[1].ID)
	}
	if p.Projects[0].Bullets[0].ID != "proj.webserv.b1" || p.Projects[0].Bullets[1].ID != "proj.webserv.b2" {
		t.Fatalf("bullet ids: %+v", p.Projects[0].Bullets)
	}
	// Delete b1, add a new bullet: b1 must not be reused, b3 must not collide.
	p.Projects[0].Bullets = []Bullet{p.Projects[0].Bullets[1], {Text: "c"}}
	Normalize(p)
	if got := p.Projects[0].Bullets[1].ID; got != "proj.webserv.b3" {
		t.Fatalf("new bullet id = %s", got)
	}
	before := MatchVersion(p)
	Normalize(p)
	if MatchVersion(p) != before {
		t.Fatal("Normalize is not idempotent")
	}
}

func TestValidation(t *testing.T) {
	p := example(t)
	p.Education[0].End = "2022-01"
	p.Languages[1].Level = "B3"
	p.Projects[0].Bullets[0].ID = p.Projects[0].Bullets[1].ID
	p.Basics.Email = "not-an-email"
	p.Preferences.EmploymentTypes = []string{"internship", "gig"}
	issues := Validate(p)
	want := []string{"education[0].end", "languages[1].level", "basics.email", "preferences.employment_types", "projects[0].bullets[1].id"}
	for _, w := range want {
		found := false
		for _, i := range issues {
			if i.Path == w && i.Severity == SevError {
				found = true
			}
		}
		if !found {
			t.Errorf("no error for %s in %+v", w, issues)
		}
	}
}

func TestFileSaveLoad(t *testing.T) {
	dir := t.TempDir()
	f := File{Path: filepath.Join(dir, FileName)}
	if p, err := f.Load(); err != nil || !p.Empty() {
		t.Fatalf("missing file should load empty: %v", err)
	}
	p := example(t)
	if _, err := f.Save(p); err != nil {
		t.Fatal(err)
	}
	p.Basics.Name = "Değişti"
	if _, err := f.Save(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.Path + ".bak"); err != nil {
		t.Fatal("backup missing")
	}
	q, err := f.Load()
	if err != nil || q.Basics.Name != "Değişti" {
		t.Fatalf("load: %v %v", err, q.Basics.Name)
	}
	bad := example(t)
	bad.Basics.Email = "x"
	if _, err := f.Save(bad); err == nil {
		t.Fatal("invalid profile must not save")
	}
	if q2, _ := f.Load(); q2.Basics.Name != "Değişti" {
		t.Fatal("invalid save modified the file")
	}
}

func TestMatchVersionIgnoresContactAndAnswers(t *testing.T) {
	p := example(t)
	v := MatchVersion(p)
	p.Basics.Email = "other@example.com"
	p.Answers[0].Answer = "başka"
	if MatchVersion(p) != v {
		t.Fatal("contact/answers must not change the match version")
	}
	p.Skills[0].Items[0].Level = "advanced"
	if MatchVersion(p) == v {
		t.Fatal("skill change must change the match version")
	}
}

func TestClassYearAndFacts(t *testing.T) {
	p := example(t)
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	if cy, ok := ClassYearAt(p, now); !ok || cy != 4 {
		t.Fatalf("class year = %d %v (start 2023-09, Dec 2026)", cy, ok)
	}
	if cy, _ := ClassYearAt(p, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)); cy != 3 {
		t.Fatalf("class year in March = %d", cy)
	}
	if _, ok := ClassYearAt(p, time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)); ok {
		t.Fatal("after graduation there is no class year")
	}
	if gy, _ := GraduationYear(p, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)); gy != 2027 {
		t.Fatalf("graduation %d", gy)
	}
	ids := FactIDs(p)
	for _, id := range []string{"edu.ornek", "exp.atolye.b2", "proj.webserv", "skill.go", "lang.ingilizce"} {
		if !ids[id] {
			t.Errorf("missing fact %s", id)
		}
	}
	txt := PromptText(p, now)
	if !strings.Contains(txt, "[proj.webserv.b2]") || strings.Contains(txt, "example.com") {
		t.Fatalf("prompt text wrong:\n%s", txt)
	}
	if g := GPA4(p); g != 3.3 {
		t.Fatalf("gpa %v", g)
	}
}
