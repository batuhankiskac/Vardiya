package profile

import (
	"strings"
	"testing"
	"time"
)

// oneOfTwo compares every word but a name by its beginning, short ones too: "a" of
// "a scanner" is in "always", "the" in "them", and a verb changes its vowel.
func TestR69AOneOfTwoSmallWords(t *testing.T) {
	for _, c := range []struct {
		name, q, a string
		want       bool // the question counts as confirmed
	}{
		{"article a, always", "Did you use SAP and a scanner?", "Yes, always", true},
		{"article a, after", "Did you use SAP and a scanner?", "Yes, after training", true},
		{"article the, them", "Did you train the staff and the interns on SAP?", "Yes, I did this for them", true},
		{"bir, birlikte", "SAP ve bir tarayıcı kullandınız mı?", "Evet, birlikte kullandık", true},
		{"both verbs, irregular", "Did you write and maintain the SAP reports?", "Yes, I wrote and maintained them", true},
		{"both verbs, irregular 2", "Did you lead and train the SAP team?", "Yes, I led and trained the team", true},
		{"control: a, no such word", "Did you use SAP and a scanner?", "Yes, every day", true},
		{"control: regular verbs", "Did you design and build the SAP reports?", "Yes, I designed and built them", true},
		{"control: one of two", "Did you use SAP and a scanner?", "Yes, I used SAP", false},
		{"control: one of two names", "SAP ve Excel kullandınız mı?", "Evet, Excel kullandım", false},
	} {
		got := AnswersOf(EvidenceText([]QA{{Question: c.q, Answer: c.a}}))
		if has := strings.HasPrefix(got, c.q); has != c.want {
			t.Errorf("%s: %q answered %q gives %q; confirmed = %v, want %v", c.name, c.q, c.a, got, has, c.want)
		}
	}
}

// A second university registered long ago, or a school whose end was never filled in, has
// no class year. The prompt must still tell of the main study.
func TestR69APromptKeepsTheMainStudy(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	uni := Education{ID: "u", School: "Örnek Üniversitesi", Degree: "Lisans", Start: "2023-09", End: "2027-06"}
	for _, c := range []struct {
		name string
		edu  []Education
	}{
		{"open university since 2016", []Education{uni, {ID: "a", School: "Örnek Açıköğretim", Degree: "Lisans", Start: "2016-09"}}},
		{"school without its end", []Education{{ID: "l", School: "Örnek Lisesi", Degree: "Lise", Start: "2018-09"}, uni}},
		{"control: alone", []Education{uni}},
		{"control: open university since 2025", []Education{uni, {ID: "a", School: "Örnek Açıköğretim", Degree: "Lisans", Start: "2025-09"}}},
	} {
		if s := PromptText(&Profile{Education: c.edu}, now); !strings.Contains(s, "expected graduation 2027") {
			t.Errorf("%s: the model is not told of the study that ends in 2027:\n%s", c.name, s)
		}
	}
}
