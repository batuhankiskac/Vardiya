package apply

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// From round 32: any "operator" licence with a class became a driving licence.
func TestBughuntR33AOperatorLicence(t *testing.T) {
	for _, c := range []struct {
		name, class string
		want        bool
	}{
		{"Water Treatment Operator License", "C", false},
		{"Vinç operatörü belgesi", "A", false},
		{"Forklift Licence", "B1", false},
		{"Forklift Certificate Class A", "", false},
		{"Forklift ehliyeti", "", false},
		{"İş makinesi sürücü belgesi", "G", true},
		{"B sınıfı ehliyet ve forklift belgesi", "", true},
		{"Sürücü belgesi", "", true},
		{"Belge", "B", true},
	} {
		if got := isDrivingLicence(profile.Licence{Name: c.name, Class: c.class}); got != c.want {
			t.Errorf("%s %q: %v, want %v", c.name, c.class, got, c.want)
		}
	}
}

// From round 32: a question about the start and the days per week lost its answer.
func TestBughuntR33AStartAndDays(t *testing.T) {
	for q, want := range map[string]bool{
		"Haftada kaç gün gelebilirsiniz ve ne zaman başlayabilirsiniz?": true,
		"When can you start and how many days per week can you work?":   true,
		"Haftada kaç gün müsaitsiniz?":                                  false,
		"When are you available for an interview?":                      false,
		"Can you start work at weekends?":                               false,
	} {
		p := profile.New()
		p.Answers = []profile.Answer{{ID: "ans.1", Question: q, Answer: "the bank answer"}}
		items, _ := baseAnswers(p, model.Job{}, "tr", time.Now())
		if got := r8bAnswer(items, QAvailability).Text == "the bank answer"; got != want {
			t.Errorf("answer to %q used = %v, want %v", q, got, want)
		}
	}
}

// "İş" folds to "is", so the Turkish question counted as English.
func TestBughuntR33ABankLanguage(t *testing.T) {
	j := model.Job{DescriptionText: "travel, seyahat"}
	for _, c := range []struct{ key, tr, en string }{
		{QTravel, "İş için seyahat edebilir misiniz?", "Are you willing to travel for work?"},
		{QTravel, "İş için seyahat edebilir misiniz?", "Willing to travel"},
		{QSalary, "Maaş beklentisi", "Salary expectation"},
	} {
		tr, en := profile.Answer{ID: "ans.1", Question: c.tr, Answer: "tr"}, profile.Answer{ID: "ans.2", Question: c.en, Answer: "en"}
		for _, bank := range [][]profile.Answer{{tr, en}, {en, tr}} {
			for _, lang := range []string{"tr", "en"} {
				p := profile.New()
				p.Answers = bank
				items, _ := baseAnswers(p, j, lang, time.Now())
				if got := r8bAnswer(items, c.key).Text; got != lang {
					t.Errorf("%s form, bank starts with %q: got the %q answer", lang, bank[0].Question, got)
				}
			}
		}
	}
}
