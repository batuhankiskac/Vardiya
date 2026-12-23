package profile

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

const polishYAML = `
schema_version: 1
basics: {name: Ayşe Örnek}
education:
  - {id: edu.a, school: Örnek Üniversitesi, degree: Lisans, field: Bilgisayar Mühendisliği, field_en: Computer Engineering}
experience:
  - id: exp.a
    company: Serbest çalışma
    role: Web geliştirici
    bullets:
      - {id: exp.a.b1, text: Web sitesi yaptı., tech: [Next.js]}
      - {id: exp.a.b2, text: "Dört müşteri için Next.js ile kurumsal web sitesi kurdu ve yayına aldı, bakımını üstlendi, hosting yönetti."}
projects:
  - {id: proj.a, name: AI ajan araçlarıyla geliştirme}
skills:
  - name: Araçlar ve alanlar
    items:
      - {id: skill.py, name: Python}
      - {id: skill.ai, name: AI kodlama ajanları}
`

type scripted struct {
	answers map[string]string
	users   map[string]string
}

func (s *scripted) Run(_ context.Context, t llm.Task, req llm.Request) (llm.Response, error) {
	if s.users == nil {
		s.users = map[string]string{}
	}
	s.users[t.Name] = req.User
	raw := json.RawMessage(s.answers[t.Name])
	if t.Validate != nil {
		if err := t.Validate(raw); err != nil {
			return llm.Response{}, err
		}
	}
	return llm.Response{JSON: raw}, nil
}

func TestBackwardCompatibleYAMLAndPick(t *testing.T) {
	p, err := Parse(polishYAML)
	if err != nil {
		t.Fatal(err)
	}
	e := p.Education[0]
	if Pick("en", e.Field, e.FieldEN, e.FieldTR) != "Computer Engineering" || Pick("tr", e.Field, e.FieldEN, e.FieldTR) != "Bilgisayar Mühendisliği" {
		t.Fatal("Pick")
	}
	// A profile without any variant still parses and round-trips.
	old := strings.ReplaceAll(polishYAML, ", field_en: Computer Engineering", "")
	p2, err := Parse(old)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := Marshal(p2)
	if strings.Contains(out, "_en") {
		t.Fatalf("empty variants must not be written:\n%s", out)
	}
}

func TestProposeAndSetLabels(t *testing.T) {
	p, _ := Parse(polishYAML)
	miss := MissingLabels(p, "en")
	for _, l := range miss {
		if l.Key == "education[0].field" {
			t.Fatal("field already has an EN variant")
		}
	}
	// Python is plain tech and is not sent; digits-changing and unchanged answers are dropped.
	r := &scripted{answers: map[string]string{"profile_labels": `{"items":[
	 {"key":"education[0].school","text":"Example University"},
	 {"key":"education[0].degree","text":"Bachelor's"},
	 {"key":"experience[0].role","text":"Web Developer"},
	 {"key":"experience[0].company","text":"Freelance"},
	 {"key":"projects[0].name","text":"Development with AI agent tools"},
	 {"key":"skills[0].name","text":"Tools and areas"},
	 {"key":"skills[0].items[1].name","text":"AI coding agents 2"}]}`}}
	props, err := ProposeLabels(context.Background(), r, p, "en", func(s string) bool { return s == "Python" })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.users["profile_labels"], "Python") {
		t.Fatal("plain tech names must not be sent")
	}
	got := map[string]string{}
	for _, pr := range props {
		got[pr.Key] = pr.Text
	}
	if got["skills[0].items[1].name"] != "" {
		t.Fatal("a translation that changes digits must be dropped")
	}
	if got["experience[0].role"] != "Web Developer" || len(got) != 6 {
		t.Fatalf("proposals: %v", got)
	}
	var edits []LabelEdit
	for k, v := range got {
		edits = append(edits, LabelEdit{Key: k, Text: v})
	}
	if n := SetLabels(p, "en", edits); n != 6 {
		t.Fatalf("stored %d", n)
	}
	if p.Experience[0].RoleEN != "Web Developer" || p.Skills[0].NameEN != "Tools and areas" {
		t.Fatal("variants not stored")
	}
	// Facts and prompts stay in the base language; variants are separate.
	if v := LabelVariants(p); !contains(v, "Web Developer") || !contains(v, "Web geliştirici") {
		t.Fatalf("variants: %v", v)
	}
	out, _ := Marshal(p)
	if !strings.Contains(out, "role_en: Web Developer") {
		t.Fatalf("yaml:\n%s", out)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestWeakBulletsAndStrengthen(t *testing.T) {
	p, _ := Parse(polishYAML)
	weak := WeakBullets(p)
	if len(weak) != 1 || weak[0].ID != "exp.a.b1" {
		t.Fatalf("weak = %+v", weak)
	}
	qs := ProposeQuestions(context.Background(), nil, p, []string{"exp.a.b1"})
	if len(qs) != 1 || len(qs[0].Questions) < 3 {
		t.Fatalf("default questions: %+v", qs)
	}
	r := &scripted{answers: map[string]string{"strengthen_bullets": `{"bullets":[{"id":"exp.a.b1","text":"Dört müşteri için Next.js ile web sitesi kurdu; sitelerin %99 erişilebilirliğini izledi.","tech":["Next.js","Kubernetes"]}]}`}}
	ans := []BulletAnswers{{ID: "exp.a.b1", Answers: []QA{{"Rolün?", "Tek başıma yaptım"}, {"Ölçek?", "4 müşteri sitesi"}, {"Boş", "  "}}}}
	props, err := Strengthen(context.Background(), r, p, ans)
	if err != nil || len(props) != 1 {
		t.Fatalf("%v %v", props, err)
	}
	if !strings.Contains(props[0].Evidence, "Tek başıma yaptım") || strings.Contains(props[0].Evidence, "Boş") {
		t.Fatalf("evidence: %q", props[0].Evidence)
	}
	if len(props[0].Tech) != 1 || props[0].Tech[0] != "Next.js" {
		t.Fatalf("invented tech must be filtered: %v", props[0].Tech)
	}
	ids, err := AddStrengthened(p, props)
	if err != nil || len(ids) != 1 || ids[0] != "exp.a.b3" {
		t.Fatalf("new ids %v %v", ids, err)
	}
	if p.Experience[0].Bullets[0].Text != "Web sitesi yaptı." {
		t.Fatal("the old bullet must stay")
	}
	nb := p.Experience[0].Bullets[2]
	if nb.Evidence == "" || nb.ID != "exp.a.b3" {
		t.Fatalf("new bullet: %+v", nb)
	}
	// Evidence now grounds the fact text and the bullet is no longer "weak".
	var found bool
	for _, f := range Facts(p) {
		if f.ID == "exp.a.b3" && strings.Contains(f.Text, "4 müşteri sitesi") {
			found = true
		}
	}
	if !found {
		t.Fatal("evidence missing from the fact text")
	}
	if nb.Supersedes != "exp.a.b1" || SupersededBy(p)["exp.a.b1"] != "exp.a.b3" {
		t.Fatalf("supersedes link missing: %+v", nb)
	}
	if strings.Contains(PromptText(p, time.Now()), "[exp.a.b1]") || len(WeakBullets(p)) != 0 {
		t.Fatal("superseded bullet must leave the prompt text and the weak list")
	}
	if _, err := AddStrengthened(p, []Strengthened{{BulletID: "nope.b1", Text: "x"}}); err == nil {
		t.Fatal("unknown bullet must fail")
	}
}
