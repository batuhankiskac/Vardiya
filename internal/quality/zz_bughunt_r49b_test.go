// file: internal/quality/zz_bughunt_r49b_test.go
package quality

import "testing"

// A copy without a city joined the openings of two cities on one board.
func TestR49DuplicateChain(t *testing.T) {
	mail := Job{ID: 1, Source: "email:linkedin", Company: "Acıbadem", Title: "Hemşire"}
	ankara := Job{ID: 2, Source: "lever", Company: "Acıbadem", Title: "Hemşire", City: "Ankara"}
	izmir := Job{ID: 3, Source: "lever", Company: "Acıbadem", Title: "Hemşire", City: "İzmir"}
	if g := FindDuplicates([]Job{ankara, izmir}); len(g) != 0 {
		t.Errorf("control: two cities of one board: %v", g)
	}
	if g := FindDuplicates([]Job{mail, ankara}); g[1] != 1 || g[2] != 1 {
		t.Errorf("control: a copy without a city: %v", g)
	}
	if g := FindDuplicates([]Job{mail, ankara, izmir}); g[2] != 0 && g[2] == g[3] {
		t.Errorf("Ankara and İzmir are shown as one job: %v", g)
	}
}

// A word in the middle or a kind of institution makes another employer.
func TestR49DuplicateOtherEmployer(t *testing.T) {
	for _, c := range []struct {
		a, b, title, city string
		want              bool
	}{
		{"İstanbul Üniversitesi", "İstanbul Teknik Üniversitesi", "Araştırma Görevlisi", "İstanbul", false},
		{"Ankara Üniversitesi", "Ankara Yıldırım Beyazıt Üniversitesi", "Hemşire", "Ankara", false},
		{"Royal Hospital", "Royal Children's Hospital", "Staff Nurse", "Melbourne", false},
		// controls
		{"Acme", "Acme Teknoloji A.Ş.", "Muhasebe Uzmanı", "İzmir", true},
		{"A101", "A101 Yeni Mağazacılık A.Ş.", "Kasiyer", "İzmir", true},
		{"İstanbul Teknik Üniversitesi", "İSTANBUL TEKNİK ÜNİVERSİTESİ", "Araştırma Görevlisi", "İstanbul", true},
		{"Bahçeşehir Koleji", "Bahçeşehir Üniversitesi", "Öğretmen", "İstanbul", false},
	} {
		g := FindDuplicates([]Job{{ID: 1, Source: "kariyer", Company: c.a, Title: c.title, City: c.city}, {ID: 2, Source: "email:linkedin", Company: c.b, Title: c.title, City: c.city}})
		if (len(g) > 0) != c.want {
			t.Errorf("%s / %s: duplicate %v, want %v", c.a, c.b, len(g) > 0, c.want)
		}
	}
}

func r49Lines(t *testing.T, lines map[string]bool) {
	t.Helper()
	for text, want := range lines {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.example", Description: text}); got != want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, want, text, f.Detail)
		}
	}
}

// The way an amount is written decided whether a lure was seen.
func TestR49LureAmounts(t *testing.T) {
	r49Lines(t, map[string]bool{
		"Günlük 2.000 TL kazan, evden çalış!":     true,
		"Earn £300 per day from home!":            true,
		"Earn up to $5000 per week from home!":    true,
		"Günlük 2000 TL kazan, evden çalış!":      true,  // control
		"Earn $300 per day from home!":            true,  // control
		"Aylık 45.000 TL net maaş, yemek ve yol.": false, // control
		"Earn £14 per hour in our care home.":     false, // control
	})
}

// Honest lines that carry a word of the rules.
func TestR49HonestLines(t *testing.T) {
	r49Lines(t, map[string]bool{
		"You will get rich experience in patient care on a busy ward.": false,
		"Bu bir network marketing işi değildir, sabit maaşlıdır.":      false,
		"NMC registration fee reimbursed after your probation.":        false,
		"PIN registration fee refunded after 6 months.":                false,
		"Avans ve ön ödeme imkanı vardır.":                             false,
		// controls
		"Get rich fast, no boss!":                        true,
		"Network marketing ile kendi işinin patronu ol!": true,
		"Registration fee of £50 before you start.":      true,
		"Ön ödeme 500 TL yatırın.":                       true,
		"We reimburse your NMC registration fee.":        false,
		"This is not network marketing.":                 false,
	})
}
