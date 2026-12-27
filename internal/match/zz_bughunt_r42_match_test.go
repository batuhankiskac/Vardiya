package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

type r42case struct {
	skill, text, lang string
	want              bool
}

func r42check(t *testing.T, cases []r42case) {
	t.Helper()
	for _, c := range cases {
		p := profile.New()
		p.Skills = []profile.SkillGroup{{Name: "s", Items: []profile.Skill{{ID: "skill.a", Name: c.skill}}}}
		if _, got := LocalFit(p, model.Job{Title: "x", Language: c.lang, DescriptionText: c.text}); (len(got) > 0) != c.want {
			t.Errorf("%q in %q (%s): %v, want %v", c.skill, c.text, c.lang, got, c.want)
		}
	}
}

func TestR42SplitPhrases(t *testing.T) {
	r42check(t, []r42case{
		{"Microsoft Excel", "Microsoft Office programlarına (Word, Excel) hakim", "tr", true},
		{"Word/Excel", "Excel ve Word bilen", "tr", true},
		{"Excel (ileri)", "ileri seviye Excel", "tr", true},
		{"Depo yönetimi", "depo ve stok yönetimi", "tr", true},
		{"Hasta bakımı", "hasta takibi ve bakımı", "tr", true},
		{"MIG kaynağı", "MIG/MAG kaynağı", "tr", true},
		{"MIG welding", "MIG and TIG welding", "en", true},
		{"İş hukuku", "iş ve sosyal güvenlik hukuku", "tr", true},
		{"Contract drafting", "drafting contracts", "en", true},
		{"Machine Learning", "makine öğrenmesi", "tr", true},
		{"Makine öğrenmesi", "Machine Learning", "en", true},
		// must stay as they are
		{"Hasta bakımı", "Hastane bakım onarım ekibi", "tr", false},
		{"Yoğun bakım", "yoğun tempoda bakım onarım", "tr", false},
	})
}

func TestR42LowerCaseNames(t *testing.T) {
	r42check(t, []r42case{
		{"Excel", "proficient in ms excel", "en", true},
		{"Excel", "experience with excel and sql", "en", true},
		{"Word", "word, excel, powerpoint", "other", true},
		{"React", "react, typescript and node", "en", true},
		{"React", "react.js developer", "en", true},
		{"React", "ReactJS", "en", true},
		{"React.js", "React and TypeScript", "en", true},
		{"Spring", "java and spring boot", "en", true},
		{"Excel", "Word&Excel", "en", true},
		{"Excel", "You excel at sales", "en", false},
	})
}

func TestR42OtherWords(t *testing.T) {
	r42check(t, []r42case{
		{"Yazılım", "Yazılı ve sözlü iletişim becerisi", "tr", false},
		{"Güvenlik", "Güvenli çalışma ortamı", "tr", false},
		{"Mimari", "Mimarların çizimlerini uygular", "tr", false},
	})
}

func TestR42LicenceForms(t *testing.T) {
	p := profile.New()
	p.Licences = []profile.Licence{{ID: "l", Name: "Sürücü belgesi", NameEN: "Driving licence", Class: "B"}}
	for text, want := range map[string]bool{
		"valid driving licence":                    true,
		"B class driving licence":                  true,
		"driving licence (category B)":             true,
		"sürücü belgesi olan, aktif araç kullanan": true,
		"B sınıfı aktif sürücü belgesi":            true,
		"B sınıfı sürücü ehliyeti olan":            true,
		"B ve C sınıfı ehliyet":                    true,
		"E sınıfı ehliyet":                         false,
		"B sınıfı iş güvenliği uzmanlığı":          false,
	} {
		if _, got := LocalFit(p, model.Job{Title: "x", Language: "tr", DescriptionText: text}); (len(got) > 0) != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}
