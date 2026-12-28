package profile

import (
	"encoding/json"
	"testing"
)

// Round 67, reviewer A: which questions of the model are asked.
func TestR67AQuestionsAsked(t *testing.T) {
	for _, c := range []struct {
		name, bullet string
		qs           []string
		want         int // 0: the general questions come instead
	}{
		{"control: plain", "Hasta takibi yaptı", []string{"Günde kaç hasta?", "Hangi birimde?", "Ne değişti?"}, 3},
		{"control: bullet's figure", "Followed 1,200 patients", []string{"How many of the 1,200 patients were children?", "In which ward, for the 1,200 patients?"}, 2},
		{"control: suggested figures", "Hasta takibi yaptı", []string{"Günde 50 hasta mı?", "Ayda 300 hasta mı?"}, 0},
		{"numbered 1.", "Hasta takibi yaptı", []string{"1. Günde kaç hasta?", "2. Hangi birimde?", "3. Ne değişti?"}, 3},
		{"numbered 1)", "Followed patients", []string{"1) How many patients a day?", "2) In which ward?", "3) What changed?"}, 3},
		{"bullet's figure, other language", "Followed 1,200 patients", []string{"1.200 hastanın kaçı çocuktu?", "1.200 hastayı hangi birimde takip ettiniz?"}, 2},
		{"bullet's figure without a separator", "Served 1200 customers", []string{"Over what period did you serve the 1,200 customers?", "What did the 1,200 customers buy?"}, 2},
	} {
		raw, _ := json.Marshal(map[string]any{"items": []BulletQuestions{{ID: "b", Questions: c.qs}}})
		if got := tailoredQuestions(raw, map[string]string{"b": c.bullet})["b"]; len(got) != c.want {
			t.Errorf("%s: %d of %d questions asked, want %d", c.name, len(got), len(c.qs), c.want)
		}
	}
}

// "About 50 a day?" is a suggestion too, after another sentence or a place.
func TestR67ASuggestionAfterACapital(t *testing.T) {
	for _, c := range []struct {
		q    string
		asks bool
	}{
		{"Did you use Office 365?", true},   // control
		{"About 50 patients a day?", false}, // control
		{"Did you see 50 patients?", false}, // control
		{"How many patients did you see? About 50 a day?", false},
		{"Günde kaç hastaya baktınız? Yaklaşık 50 mi?", false},
		{"Şişli Migros'ta 12 kişilik bir ekibi mi yönettiniz?", false},
	} {
		if got := !suggestsFigure(c.q, "Hasta baktı"); got != c.asks {
			t.Errorf("%q asked = %v, want %v", c.q, got, c.asks)
		}
	}
}
