package profile

import (
	"encoding/json"
	"strings"
	"testing"
)

const r15cCV = `Deniz Örnek
Örnek Üniversitesi, Lojistik, Yüksek Lisans, 2022 - 2024
Depo Elemanı, Örnek Lojistik, 2021 - 2022
- Sevkiyat evraklarını hazırladı.
İngilizce C1`

func r15cProp(t *testing.T, cur *Profile, doc string) ImportProposal {
	t.Helper()
	var r cvResult
	if err := json.Unmarshal([]byte(doc), &r); err != nil {
		t.Fatal(err)
	}
	return buildProposal(cur, r, r15cCV)
}

// A second degree of the same university is not "already in the profile".
func TestBughuntR15CSecondDegree(t *testing.T) {
	cur := &Profile{Education: []Education{{ID: "edu.a", School: "Örnek Üniversitesi", Degree: "Lisans", Field: "Lojistik", Start: "2018", End: "2022"}}}
	p := r15cProp(t, cur, `{"education":[{"school":"Örnek Üniversitesi","degree":"Yüksek Lisans","field":"Lojistik","start":"2022","end":"2024","quote":"Örnek Üniversitesi, Lojistik, Yüksek Lisans"}]}`)
	if len(p.Changes) != 1 || p.Changes[0].Duplicate {
		t.Errorf("marked as already there: %+v", p.Changes)
	}
}

// The bullet's text claims more than the CV line it quotes.
func TestBughuntR15CBulletBeyondQuote(t *testing.T) {
	cur := &Profile{Experience: []Experience{{ID: "exp.a", Company: "Örnek Lojistik", Role: "Depo Elemanı", Start: "2021"}}}
	p := r15cProp(t, cur, `{"experience":[{"company":"Örnek Lojistik","role":"Depo Elemanı","type":"full_time","start":"2021","end":"2022","quote":"Depo Elemanı, Örnek Lojistik","bullets":[{"text":"Depo ekibine liderlik etti ve müşteri memnuniyetini artırdı.","tech":[],"quote":"Sevkiyat evraklarını hazırladı."}]}]}`)
	for _, c := range p.Changes {
		if c.Section == "bullet" && !strings.Contains(r15cCV, c.Quote) {
			t.Errorf("quote shown as CV text is not in the CV: %q", c.Quote)
		}
	}
}
