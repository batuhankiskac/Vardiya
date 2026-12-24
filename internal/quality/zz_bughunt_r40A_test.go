package quality

import (
	"strings"
	"testing"
)

// The infinitive at the end of a line of duties also ends what a fraud text
// asks for: "give a deposit and start".
func TestBughuntR40AFeeBeforeStart(t *testing.T) {
	for text, want := range map[string]bool{
		"Depozito vererek paket işine başlamak.":                        true,
		"Kit satın alarak satışa başlamak.":                             true,
		"Eğitim ücreti alınır, sonra işe başlamak.":                     true,
		"Ücret karşılığı eğitim almak ve sonrasında işe başlamak.":      true,
		"Ön ödeme ve satın alma süreçlerini yürütmek.":                  false,
		"Kayıt ücretini alarak üyelik işlemlerini başlatmak.":           false,
		"Kayıt ücreti ve taksit planlarını velilere anlatmak.":          false,
		"Araç kiralama sözleşmesi hazırlamak, depozito almak.":          false,
		"Kayıt ücreti makbuzlarını düzenlemek, velileri bilgilendirmek": false,
	} {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.b", Description: text}); got != want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, want, text, f.Detail)
		}
	}
}

// Copies of one opening with the city of the job in the title, or with a remark
// in its middle, were no longer duplicates.
func TestBughuntR40ACopiesWithCityOrRemark(t *testing.T) {
	long := strings.Repeat("We offer health insurance, a training budget and flexible hours to everybody in our team. ", 4)
	for _, c := range []struct {
		a, b, city string
		want       bool
	}{
		{"Satış Danışmanı Ankara", "Satış Danışmanı", "Ankara", true}, {"Verkäufer (m/w/d) in Berlin", "Verkäufer (m/w/d)", "Berlin", true},
		{"SATIŞ DANIŞMANI ISTANBUL", "Satış Danışmanı", "İstanbul", true}, {"Frontend Engineer (Remote) - Web Platform", "Frontend Engineer - Web Platform", "Berlin", true},
		{"Kasiyer", "Kasiyer Kadıköy", "İstanbul", false}, {"Satış Danışmanı Ankara", "Mağaza Müdürü Ankara", "Ankara", false},
		{"Frontend Engineer (Remote) - Web Platform", "Frontend Engineer - Mobile Platform", "Berlin", false}, {"Senior Engineer in Berlin", "Engineer in Berlin", "Berlin", false},
		{"Ankara", "Ankara", "Ankara", true},
	} {
		for _, p := range [][2]string{{c.a, c.b}, {c.b, c.a}} {
			g := FindDuplicates([]Job{{ID: 1, Source: "lever", Company: "Acme GmbH", Title: p[0], City: c.city, Description: long},
				{ID: 2, Source: "email:linkedin", Company: "Acme", Title: p[1], City: c.city, Description: long}})
			if (len(g) > 0) != c.want {
				t.Errorf("%q and %q: duplicate %v, want %v", p[0], p[1], len(g) > 0, c.want)
			}
		}
	}
	// The same title, but only one board states the city.
	if g := FindDuplicates([]Job{{ID: 1, Source: "lever", Company: "Acme", Title: "Kasiyer Ankara", City: "Ankara"},
		{ID: 2, Source: "email:linkedin", Company: "Acme", Title: "Kasiyer Ankara"}}); len(g) == 0 {
		t.Error("equal titles are no duplicates when one city is unknown")
	}
}
