package match

import (
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestSkillInflections(t *testing.T) {
	for _, c := range []struct {
		skill, text, lang string
		want              bool
	}{
		{"Hasta bakımı", "Hastaların bakımından sorumlu", "tr", true},
		{"Hasta bakımı", "Hastane bakım onarım ekibi", "tr", false},
		{"Enfeksiyon kontrolü", "enfeksiyon kontrol kuralları", "tr", true},
		{"Hemşirelik", "hemşireliğinde deneyim", "tr", true},
		{"Excel", "Excel'de rapor hazırlar", "tr", true},
		{"Excel", "word, excel bilen", "tr", true},
		{"Excel", "You excel at sales", "en", false},
		{"Logo", "mağaza logo ve tabela işleri", "tr", false},
		{"Logo", "Logo Tiger bilen", "tr", true},
		{"Java", "JavaScript", "en", false},
		{"Java", "Java, Spring", "en", true},
		{"C#", "C++ and C", "en", false},
		{"C++", "modern C++17 or C++", "en", true},
		{"Go", "Experience with Go.", "en", true},
		{"Marketing", "You open a new market", "en", false},
		{"Kasa", "kasada çalışacak", "tr", true},
		{"Satış", "satın alma", "tr", false},
		{"SAP", "sapma analizi", "tr", false},
		{"CI/CD", "CI/CD pipelines", "en", true},
	} {
		_, got := LocalFit(skillProfile(c.skill), model.Job{Title: "x", Language: c.lang, DescriptionText: c.text})
		if slices.Contains(got, c.skill) != c.want {
			t.Errorf("%q in %q: %v, want %v", c.skill, c.text, got, c.want)
		}
	}
}

func TestLicenceSkill(t *testing.T) {
	p := profile.New()
	p.Licences = []profile.Licence{{ID: "l", Name: "Sürücü belgesi", Class: "B"}, {ID: "h", Name: "Hemşirelik diploması"}}
	for text, want := range map[string]int{
		"B sınıfı ehliyet sahibi": 1, "E sınıfı sürücü belgesi": 0, "class B driver's license": 1, "Hemşirelik diplomasına sahip": 1, "ehliyet (B)": 1,
	} {
		if _, got := LocalFit(p, model.Job{Title: "x", Language: "tr", DescriptionText: text}); len(got) != want {
			t.Errorf("%q: %v, want %d", text, got, want)
		}
	}
}
