package profile

import (
	"encoding/json"
	"strings"
	"testing"
)

// r95bPropose compares a CV with a profile. The CV text is every value of doc.
func r95bPropose(t *testing.T, cur *Profile, doc map[string]any) []ImportChange {
	t.Helper()
	var words []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			words = append(words, x)
		case map[string]any:
			for _, y := range x {
				walk(y)
			}
		case []any:
			for _, y := range x {
				walk(y)
			}
		}
	}
	walk(doc)
	b, _ := json.Marshal(doc)
	var r cvResult
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return buildProposal(cur, r, strings.Join(words, "\n")).Changes
}

func r95bJob(company, role, start, end string, bullets ...string) map[string]any {
	bl := []any{}
	for _, s := range bullets {
		bl = append(bl, map[string]any{"text": s, "quote": s})
	}
	return map[string]any{"experience": []any{map[string]any{"company": company, "role": role, "start": start, "end": end, "quote": company, "bullets": bl}}}
}

// The same CV again after the title of a job was changed by hand.
func TestBughuntR95BRetitledJob(t *testing.T) {
	for _, c := range []struct {
		name, role, start, end string
		dup                    bool
	}{
		{"title changed by hand, ended", "Depo Sorumlusu", "2019-03", "2021-05", true},
		{"control: unchanged", "Lojistik Uzmanı", "2019-03", "2021-05", true},
		{"control: longer title", "Kıdemli Lojistik Uzmanı", "2019-03", "2021-05", true},
		{"control: promotion", "Lojistik Müdürü", "2021-06", "2023-01", false},
		{"control: only the year agrees", "Depo Sorumlusu", "2019-09", "2021-05", false},
	} {
		cur := &Profile{Experience: []Experience{{ID: "exp.a", Company: "Örnek Lojistik", Role: "Lojistik Uzmanı", Start: "2019-03", End: "2021-05"}}}
		got := r95bPropose(t, cur, r95bJob("Örnek Lojistik A.Ş.", c.role, c.start, c.end))
		if len(got) != 1 || got[0].Duplicate != c.dup {
			t.Errorf("%s: %+v, want duplicate %v", c.name, got, c.dup)
		}
	}
}

// The same CV again after a bullet was reworded by hand.
func TestBughuntR95BRewordedBullet(t *testing.T) {
	const cv = "30 yataklı serviste hasta kabulü ve taburculuk eğitimini yürüttü"
	for _, c := range []struct {
		name, have string
		dup        bool
	}{
		{"one word changed", "32 yataklı serviste hasta kabulü ve taburculuk eğitimini yürüttü.", true},
		{"words added", "30 yataklı dahiliye servisinde hasta kabulü ve taburculuk eğitimini tek başına yürüttü.", true},
		{"control: unchanged", cv + ".", true},
		{"control: another duty", "Enfeksiyon kontrol komitesinin el hijyeni gözlemlerine katıldı.", false},
	} {
		cur := &Profile{Experience: []Experience{{ID: "exp.a", Company: "Örnek Hastanesi", Role: "Hemşire", Start: "2019-03", End: "2021-05", Bullets: []Bullet{{ID: "exp.a.b1", Text: c.have}}}}}
		got := r95bPropose(t, cur, r95bJob("Örnek Hastanesi", "Hemşire", "2019-03", "2021-05", cv))
		if len(got) != 2 || got[1].Section != "bullet" || got[1].Duplicate != c.dup {
			t.Errorf("%s: %+v, want duplicate %v", c.name, got, c.dup)
		}
	}
}

// One telephone number has several spellings, one driving licence several names.
func TestBughuntR95BSameFactOtherSpelling(t *testing.T) {
	for _, c := range []struct {
		phone string
		same  bool
	}{
		{"+905550000001", true}, {"0555 000 00 01", true}, {"555 000 00 01", true},
		{"+90 (555) 000 00 01", true}, // control
		{"0555 000 00 02", false},     // control
	} {
		got := r95bPropose(t, &Profile{Basics: Basics{Phone: "+90 555 000 00 01"}}, map[string]any{"basics": map[string]any{"phone": c.phone}})
		if (len(got) == 0) != c.same {
			t.Errorf("phone %s: %+v, want the same number %v", c.phone, got, c.same)
		}
	}
	for _, c := range []struct {
		name, class string
		dup         bool
	}{
		{"Ehliyet", "B", true}, {"Driving licence", "B", true},
		{"Sürücü belgesi", "B", true},     // control
		{"Sürücü belgesi", "CE", false},   // control: another class
		{"Forklift ehliyeti", "", false},  // control: another licence
		{"Hemşirelik tescili", "", false}, // control
	} {
		got := r95bPropose(t, &Profile{Licences: []Licence{{ID: "lic.a", Name: "Sürücü belgesi", Class: "B"}}},
			map[string]any{"licences": []any{map[string]any{"name": c.name, "class": c.class, "quote": c.name + " " + c.class}}})
		if len(got) != 1 || got[0].Duplicate != c.dup {
			t.Errorf("licence %s %s: %+v, want duplicate %v", c.name, c.class, got, c.dup)
		}
	}
}
