package match

import (
	"slices"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func r43skill(skill, text, lang string) bool {
	p := profile.New()
	p.Skills = []profile.SkillGroup{{Name: "s", Items: []profile.Skill{{ID: "a", Name: skill}}}}
	_, g := LocalFit(p, model.Job{Title: "x", Language: lang, DescriptionText: text})
	return slices.Contains(g, skill)
}

func TestR43EverydayPhrases(t *testing.T) {
	for _, r := range [][3]string{
		{"Next.js", "What happens next? In the next step we call you.", "en"},
		{"Next.js", "Next steps: we call you.", "en"},
		{"Microsoft Windows", "Clean windows and floors.", "en"},
		{"Microsoft Forms", "Patients fill in forms.", "en"},
		{"Team management", "You report to the management team.", "en"},
		{"Team leadership", "Join our leadership team.", "en"},
		{"Takım yönetimi", "Yönetim takımına rapor verir.", "tr"},
		{"Food safety", "Serve food and drinks, wear safety shoes.", "en"},
		{"Access", "Knowledge of SQL and access to a car.", "en"},
		{"Teams", "Experience in Python and teams across the company.", "en"},
		{"Go", "Be ready to go and excel.", "en"},
	} {
		if r43skill(r[0], r[1], r[2]) {
			t.Errorf("%s found in %q", r[0], r[1])
		}
	}
	for _, r := range [][3]string{
		{"Next.js", "React, Next, TypeScript", "en"},
		{"Next.js", "NextJS experience", "en"},
		{"Microsoft Windows", "Windows Server and MS Windows", "en"},
		{"Food safety", "Food and beverage safety", "en"},
		{"Contract drafting", "Drafting contracts", "en"},
	} {
		if !r43skill(r[0], r[1], r[2]) {
			t.Errorf("%s missed in %q", r[0], r[1])
		}
	}
}

func TestR43DrivingLicence(t *testing.T) {
	p := profile.New()
	p.Licences = []profile.Licence{{ID: "l", Name: "Sürücü belgesi", NameEN: "Driving licence", Class: "B"}}
	for x, want := range map[string]bool{
		"Medeni hakları kullanma ehliyetine sahip olmak.": false,
		"Fiil ehliyetine sahip olmak.":                    false,
		"A ehliyeti olan moto kurye":                      false,
		"Plan the driver's daily route.":                  false,
		"Driving license - e.g. for vans":                 true,
		"I'd like a driving licence":                      true,
		"sürücü belgesi olan (d. 1990)":                   true,
		"driver's license required":                       true,
	} {
		if _, g := LocalFit(p, model.Job{Title: "x", Language: "tr", DescriptionText: x}); (len(g) > 0) != want {
			t.Errorf("found %v in %q, want %v", g, x, want)
		}
	}
}

// The Today page fits up to 2000 postings at once.
func BenchmarkLocalFit(b *testing.B) {
	p := profile.New()
	g := profile.SkillGroup{Name: "s"}
	for s := range strings.SplitSeq("Go,Python,React,Excel,PostgreSQL,Docker,Kubernetes,Git,AWS,Word,Java,TypeScript,Node.js,Machine learning,Data analysis,Project management,Patient care,CI/CD,SQL,Linux,Teams,Access,Power BI,Tableau,C++,C#,R,Figma,Jira,Next.js", ",") {
		g.Items = append(g.Items, profile.Skill{ID: s, Name: s})
	}
	p.Skills = []profile.SkillGroup{g}
	para := "You will work with product teams across the company and build reliable services that our customers use every day. You have access to modern tools, and you go on to own a part of the platform. We value people who care, communicate well in other words and make decisions with data. "
	f := newLocalFitter(p)
	j := model.Job{Title: "Backend Engineer", Language: "en", DescriptionText: strings.Repeat(para, 30)[:6000]}
	for b.Loop() {
		f.fit(j)
	}
}
