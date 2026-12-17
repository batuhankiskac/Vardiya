package apply

import (
	"github.com/batuhankiskac/vardiya/internal/model"
	"os"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

const testProfile = `
schema_version: 1
basics: {name: Ayşe Örnek, email: ayse@example.com}
experience:
  - id: exp.atolye
    company: Atölye Yazılım
    role: Yaz Stajyeri
    start: "2025-07"
    end: "2025-08"
    bullets:
      - id: exp.atolye.b1
        text: Go ile yazılmış REST servisine sayfalama ve filtreleme uç noktaları ekledi.
        tech: [Go, REST, PostgreSQL]
      - id: exp.atolye.b2
        text: İki kişilik ekipte testleri CI hattında çalıştırdı ve süreyi 12 dakikadan 8 dakikaya indirdi.
        tech: [GitHub Actions]
projects:
  - id: proj.webserv
    name: WebServ
    tech: [C++, Linux]
    bullets:
      - id: proj.webserv.b1
        text: C++98 ile HTTP/1.1 sunucusu yazdı.
        tech: [C++]
skills:
  - name: Araçlar
    items:
      - {name: Go, aliases: [Golang]}
      - {name: PostgreSQL, aliases: [Postgres]}
      - {name: Docker}
      - {name: GitHub Actions}
`

func fixtureProfile(t *testing.T) (*profile.Profile, *Lexicon) {
	t.Helper()
	p, err := profile.Parse(testProfile)
	if err != nil {
		t.Fatal(err)
	}
	return p, NewLexicon(p)
}

func bulletCorpus(p *profile.Profile, id string) Corpus {
	return corpusFor(p, []string{id}, nil)
}

func kinds(fs []Flag) string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Severity+":"+f.Kind+":"+f.Term)
	}
	return strings.Join(out, ", ")
}

func TestCheckBullets(t *testing.T) {
	p, lx := fixtureProfile(t)
	cases := []struct {
		name, id, text string
		want           []string // exact "severity:kind:term" entries; nil = clean
	}{
		{"faithful rephrase", "exp.atolye.b1", "Added pagination and filtering endpoints to a REST service written in Go.", nil},
		{"alias Golang allowed", "exp.atolye.b1", "Extended a Golang REST service with pagination.", nil},
		{"alias Postgres allowed", "exp.atolye.b1", "Built REST endpoints backed by Postgres in Go.", nil},
		{"turkish original", "exp.atolye.b1", "Go ile yazılmış REST servisine sayfalama ve filtreleme uç noktaları ekledi.", nil},
		{"uppercase diacritics fold", "exp.atolye.b1", "ATÖLYE YAZILIM bünyesinde Go ile REST servisine uç noktalar ekledi.", nil},
		{"turkish suffix on tech", "exp.atolye.b1", "Go'da yazılmış REST servisine PostgreSQL'e dayalı filtreleme ekledi.", nil},
		{"invented percentage", "exp.atolye.b1", "Added pagination to a Go REST service, improving latency by 40%.", []string{"error:number:40%"}},
		{"invented tech", "exp.atolye.b1", "Added pagination to a Go REST service deployed on Kubernetes.", []string{"error:tech:Kubernetes"}},
		{"tech elsewhere in profile is a warning", "exp.atolye.b1", "Added pagination to a Go REST service packaged with Docker.", []string{"warn:tech:Docker"}},
		{"invented year", "exp.atolye.b1", "Added pagination to a Go REST service in 2024.", []string{"error:number:2024"}},
		{"number word wrong", "exp.atolye.b2", "Ran tests in CI as part of a three-person team.", []string{"error:number:three"}},
		{"number word right (tr iki = two)", "exp.atolye.b2", "Ran tests in CI as part of a two-person team, cutting the run from 12 to 8 minutes.", nil},
		{"number changed", "exp.atolye.b2", "Cut the CI run from 12 to 5 minutes.", []string{"error:number:5"}},
		{"glued digits are names", "proj.webserv.b1", "Wrote an HTTP/1.1 server in C++98.", nil},
		{"month from the item header is fine", "exp.atolye.b1", "Added pagination in July to a Go REST service.", nil}, // header says 2025-07
		{"month not in source", "exp.atolye.b1", "Added pagination in March to a Go REST service.", []string{"error:date:March"}},
		{"month absent everywhere", "proj.webserv.b1", "Wrote the server in March in C++98.", []string{"error:date:March"}},
		{"invented company", "exp.atolye.b1", "Added pagination at Trendyol to a Go REST service.", []string{"error:proper:Trendyol"}},
		{"invented acronym", "exp.atolye.b1", "Added pagination to a Go REST service with OAuth.", []string{"error:tech:OAuth"}},
		{"go as a verb is not Go", "proj.webserv.b1", "Learned to go deep on C++98 sockets.", nil},
		{"inflation", "proj.webserv.b1", "Led the C++98 HTTP/1.1 server effort as senior engineer.", []string{"warn:inflation:senior", "warn:inflation:led"}},
		{"banned phrase", "proj.webserv.b1", "Wrote an HTTP/1.1 server in C++98 as a fast learner.", []string{"error:banned:fast learner"}},
	}
	for _, c := range cases {
		got := Check(lx, c.text, bulletCorpus(p, c.id))
		var gs []string
		for _, f := range got {
			gs = append(gs, f.Severity+":"+f.Kind+":"+f.Term)
		}
		if strings.Join(gs, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s:\n  text: %s\n  got:  %v\n  want: %v", c.name, c.text, gs, c.want)
		}
	}
}

func TestCheckProseUsesJobText(t *testing.T) {
	p, lx := fixtureProfile(t)
	c := corpusFor(p, []string{"exp.atolye.b1"}, nil)
	c.JobCounts = true
	c.Job = []string{"Acme Robotics builds warehouse robots. You will work with Kubernetes and ROS. The program lasts 6 months."}
	got := Check(lx, "At Acme Robotics I would work on Kubernetes next to the Go REST service I extended; the 6 months fit my schedule.", c)
	var gs []string
	for _, f := range got {
		gs = append(gs, f.Severity+":"+f.Kind+":"+f.Term)
	}
	// Employer name and numbers from the posting are fine; the posting's
	// technology is only a warning in prose.
	want := []string{"warn:number:6", "warn:tech:Kubernetes"}
	if strings.Join(gs, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v want %v", gs, want)
	}
	// The same text as a CV bullet (job text does not ground) is an error.
	c.JobCounts = false
	if f := Check(lx, "Worked with Kubernetes.", c); !HasErrors(f) {
		t.Fatalf("a CV bullet must not claim the posting's technology: %v", kinds(f))
	}
}

func TestNumberNormalisation(t *testing.T) {
	norm := func(s string) string {
		var out []string
		for _, n := range numbersIn(s) {
			out = append(out, n.norm)
		}
		return strings.Join(out, ",")
	}
	for in, want := range map[string]string{
		"10k users":           "10000",
		"10,000 users":        "10000",
		"10.000 kullanıcı":    "10000",
		"3,5 puan":            "3.5",
		"improved by 40%":     "40%",
		"C++98 and S3 and 3D": "",
		"in 2025":             "2025",
		"three of them":       "3",
		"iki kişi":            "2",
		"2x faster":           "2",
	} {
		if got := norm(in); got != want {
			t.Errorf("numbers(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBannedPhrasesFoldTurkish(t *testing.T) {
	_, lx := fixtureProfile(t)
	for _, text := range []string{"DİNAMİK EKİBİNİZE katılmak isterim.", "Dinamik ekibinize katkı sağlamak", "Bu işe TUTKULUYUM.", "I am writing to express my interest in this role."} {
		fs := Check(lx, text, Corpus{})
		found := false
		for _, f := range fs {
			if f.Kind == FlagBanned {
				found = true
			}
		}
		if !found {
			t.Errorf("banned phrase not caught in %q (%v)", text, kinds(fs))
		}
	}
	if fs := Check(lx, "Ran the test suite nightly.", Corpus{}); len(fs) != 0 {
		t.Errorf("clean text flagged: %v", kinds(fs))
	}
}

func TestLexiconAliasesFromProfile(t *testing.T) {
	p, _ := profile.Parse(`
schema_version: 1
basics: {name: A B}
skills:
  - name: G
    items:
      - {name: Frobnicator, aliases: [Frob]}
experience:
  - {id: exp.x, company: X, role: Y, bullets: [{id: exp.x.b1, text: Used Frobnicator daily}]}
`)
	lx := NewLexicon(p)
	fs := Check(lx, "Used Frob daily.", corpusFor(p, []string{"exp.x.b1"}, nil))
	if len(fs) != 0 {
		t.Fatalf("alias from profile skills should be allowed: %v", kinds(fs))
	}
}

// Rephrasing a Turkish fact into English must not flag plain translations as
// invented names; real inventions stay errors.
func TestCheckTranslatedTerms(t *testing.T) {
	raw, err := os.ReadFile("../../docs/profile.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := profile.Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	lx := NewLexicon(p)
	c := letterCorpus(p, []string{"exp.atolye.b1"}, model.Job{Company: "Acme"})
	cases := []struct {
		name, text string
		wantErr    bool
	}{
		{"degree and field", "I study Computer Engineering at a technical university.", false},
		{"role", "I worked as a Summer Intern at Atölye Yazılım on a Go REST service.", false},
		{"section words", "Education and Experience: Software Development.", false},
		{"invented company", "I worked as a Summer Intern at Trendyol.", true},
		{"invented field", "I study Aerospace Engineering.", true},
	}
	for _, tc := range cases {
		fs := Check(lx, tc.text, c)
		if HasErrors(fs) != tc.wantErr {
			t.Errorf("%s: %q -> %s (wantErr=%v)", tc.name, tc.text, kinds(fs), tc.wantErr)
		}
	}
}
