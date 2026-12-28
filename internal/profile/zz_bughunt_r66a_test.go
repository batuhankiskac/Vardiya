package profile

import (
	"encoding/json"
	"testing"
)

// A question that suggests a figure is not asked: nobody can tell what "yes, for 2 years"
// says about it.
func TestR66AQuestionsSuggestNoFigure(t *testing.T) {
	const bullet = "Günde 40 hastaya baktı"
	for _, c := range []struct {
		q    string
		asks bool
	}{
		{"Günde kaç hastaya baktınız?", true},
		{"40 hastanın kaçı iyileşti?", true}, // the bullet's own
		{"Did you work with ISO 9001?", true},
		{"Did you manage B2B sales?", true},
		{"Did you use Office 365?", true},
		{"Günde 50 hastaya baktınız mı?", false},
		{"Did you serve 1,000 customers?", false},
		{"Did you have 10k users?", false},
		{"Did you handle USD 40,000?", false},
		{"Did you complete a 200-hour training?", false},
	} {
		raw, _ := json.Marshal(map[string]any{"items": []BulletQuestions{{ID: "b", Questions: []string{c.q, "Hangi birimde?", "Ne değişti?"}}}})
		if got := len(tailoredQuestions(raw, map[string]string{"b": bullet})["b"]) == 3; got != c.asks {
			t.Errorf("%q asked = %v, want %v", c.q, got, c.asks)
		}
	}
}
