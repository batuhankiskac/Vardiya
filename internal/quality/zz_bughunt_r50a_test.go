// file: internal/quality/zz_bughunt_r50a_test.go
package quality

import "testing"

func r50Lines(t *testing.T, lines map[string]bool) {
	t.Helper()
	for text, want := range lines {
		if f, got := suspicious(Job{Company: "Acme", URL: "https://a.example", Description: text}); got != want {
			t.Errorf("flagged %v, want %v: %s (%s)", got, want, text, f.Detail)
		}
	}
}

// "No experience in network marketing needed" is the lure itself, not a denial.
func TestR50LuresNoLongerSeen(t *testing.T) {
	r50Lines(t, map[string]bool{
		"Network marketing ile kendi işinin patronu ol!":              true,  // control
		"Bu bir network marketing işi değildir, sabit maaşlıdır.":     false, // control
		"Get rich fast, no boss!":                                     true,  // control
		"You will get rich experience in patient care.":               false, // control
		"Network marketing deneyimi şart değildir, eğitim veriyoruz.": true,
		"Ağ pazarlama tecrübeniz olması şart değil, hemen başlayın.":  true,
		"Get rich in 30 days!":                                        true,
		"Get rich by working two hours a day.":                        true,
	})
}

// Ordinary wages in pounds became lures.
func TestR50HonestWages(t *testing.T) {
	r50Lines(t, map[string]bool{
		"Earn £300 per day from home!":                                    true,  // control
		"Earn £14 per hour in our care home.":                             false, // control
		"Earn £14.50 per hour driving patients from home to hospital.":    false,
		"Earn up to £150 per day delivering parcels from your home town.": false,
	})
}

// "&", "and" and "ve" are one word; a legal name has them where the short one does not.
func TestR50DuplicateAndInTheName(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Marks & Spencer", "Marks & Spencer Ltd.", true},                // control
		{"İstanbul Üniversitesi", "İstanbul Teknik Üniversitesi", false}, // control
		{"Marks & Spencer", "Marks and Spencer", true},
		{"Ernst & Young", "Ernst and Young", true},
		{"Yapı Kredi Bankası", "Yapı ve Kredi Bankası A.Ş.", true},
	} {
		g := FindDuplicates([]Job{{ID: 1, Source: "kariyer", Company: c.a, Title: "Muhasebe Uzmanı", City: "İzmir"}, {ID: 2, Source: "email:linkedin", Company: c.b, Title: "Muhasebe Uzmanı", City: "İzmir"}})
		if (len(g) > 0) != c.want {
			t.Errorf("%s / %s: duplicate %v, want %v", c.a, c.b, len(g) > 0, c.want)
		}
	}
}
