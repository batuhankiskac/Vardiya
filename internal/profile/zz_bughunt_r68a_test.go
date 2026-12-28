package profile

import (
	"strings"
	"testing"
)

// Round 68, reviewer A: the answer names one, or both, of two things in the question.
func TestR68AJoined(t *testing.T) {
	for _, c := range []struct {
		name, q, a, word string
		want             bool // word of the question counts as said
	}{
		{"control: one of two, tr", "SAP ve Excel kullandınız mı?", "Evet, Excel kullandım", "SAP", false},
		{"control: one of two, en", "Did you use SAP and Excel?", "Yes, I used Excel", "SAP", false},
		{"control: plain yes, two words", "Did you use SAP and Microsoft Excel?", "Yes, every day", "SAP", true},
		{"control: both, tr", "SAP ve Excel kullandınız mı?", "Evet, SAP ve Excel kullandım", "SAP", true},
		{"control: plain yes, Excel ile", "SAP raporunu Excel ile hazırladınız mı?", "Evet, hazırladım", "SAP", true},
		{"control: plain yes, two verbs", "Did you design and build the SAP reports?", "Yes, every week", "SAP", true},
		// invented
		{"INV second name of two words, en", "Did you use SAP and Microsoft Excel?", "Yes, I used Excel", "SAP", false},
		{"INV second name of two words, tr", "SAP ve Microsoft Excel kullandınız mı?", "Evet, Excel kullandım", "SAP", false},
		{"INV first name of two words, en", "Did you use Logo Tiger and SAP?", "Yes, I used Logo", "SAP", false},
		{"INV case endings", "Excel'i ve SAP'yi kullandınız mı?", "Evet, Excel kullandım", "SAP", false},
		{"INV beginning of another word", "Did you use Java and JavaScript?", "Yes, I used JavaScript", "Java ", false},
		// lost
		{"LOST two verbs, en", "Did you design and build the SAP reports?", "Yes, I designed and built them", "SAP", true},
		{"LOST ile = with", "SAP raporunu Excel ile hazırladınız mı?", "Evet, Excel ile hazırladım", "SAP", true},
		{"LOST ile = with 2", "SAP raporunu Excel ile hazırladınız mı?", "Evet, her hafta Excel kullandım", "SAP", true},
		{"LOST only about something else", "SAP ve Excel kullandınız mı?", "Evet, ikisini de, yalnızca yazın", "SAP", true},
	} {
		got := AnswersOf(EvidenceText([]QA{{Question: c.q, Answer: c.a}}))
		if has := strings.Contains(got+" ", c.word); has != c.want {
			t.Errorf("%s: %q answered %q gives %q; %q in it = %v, want %v", c.name, c.q, c.a, got, c.word, has, c.want)
		}
	}
}
