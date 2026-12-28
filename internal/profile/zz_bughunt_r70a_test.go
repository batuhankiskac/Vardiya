package profile

import (
	"strings"
	"testing"
)

// Round 70, reviewer A. Two joined verbs, of which the user confirms only one.
func TestR70AOneOfTwoVerbs(t *testing.T) {
	for _, c := range []struct {
		name, q, a string
		want       bool // the question counts as confirmed
	}{
		{"somebody else did the other", "Did you write and maintain the SAP reports?", "Yes, I wrote and my colleague maintained them", false},
		{"somebody else, boss", "Did you plan and manage the budget?", "Yes, I planned and my boss approved", false},
		{"short Turkish stem, one of two", "Raporları yazdınız ve düzenlediniz mi?", "Evet, yazdım", false},
		{"short English verb, one of two", "Did you fix and test the machines?", "Yes, I fixed them", false},
		{"short Turkish stem, both", "Raporları yazdınız ve düzenlediniz mi?", "Evet, hem yazdım hem düzenledim", true},
		{"short English verb, both", "Did you fix and test the machines?", "Yes, I fixed them and tested them", true},
		{"control: both, joined", "Did you write and maintain the SAP reports?", "Yes, I wrote and maintained them", true},
		{"control: both, joined (TR)", "Raporları yazdınız ve düzenlediniz mi?", "Evet, yazdım ve düzenledim", true},
		{"control: long verb, one of two", "Did you plan and manage the budget?", "Yes, I planned it", false},
		{"control: long verb, one of two (TR)", "Raporları hazırladınız ve sundunuz mu?", "Evet, hazırladım", false},
		{"control: article, always", "Did you use SAP and a scanner?", "Yes, always", true},
		{"control: the, them", "Did you train the staff and the interns on SAP?", "Yes, I did this for them", true},
		{"control: plain yes", "Did you fix and test the machines?", "Yes, every day", true},
	} {
		got := AnswersOf(EvidenceText([]QA{{Question: c.q, Answer: c.a}}))
		if has := strings.HasPrefix(got, c.q); has != c.want {
			t.Errorf("%s: %q answered %q gives %q; confirmed = %v, want %v", c.name, c.q, c.a, got, has, c.want)
		}
	}
}
