package apply

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 65, reviewer A.

type r65aRow = struct {
	q, a, text string
	flagged    bool
}

// An answer that opens with a verb is taken for a yes, whatever the verb says.
func TestR65AAVerbThatIsNoYes(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Günde 50 hastaya baktınız mı?", "Baktım", "Günde 50 hastaya baktı.", false},                     // control
		{"Excel kullandınız mı?", "Kullandım", "Excel ile rapor hazırladı.", false},                       // control
		{"Did you use Excel?", "I did, every day", "Used Excel for reports every day.", false},            // control
		{"Günde 50 hastaya baktınız mı?", "Hatırlamıyorum", "Günde 50 hastaya baktı.", true},              // control
		{"Did you use SAP?", "No, by hand", "Used SAP for invoices.", true},                               // control
		{"Günde 50 hastaya baktınız mı?", "Unuttum", "Günde 50 hastaya baktı.", true},                     // bug
		{"SAP kullandınız mı?", "Stajyerdim, sadece izledim", "SAP kullandı.", true},                      // bug
		{"SAP kullandınız mı?", "Artık Excel kullanılıyor", "SAP kullandı.", true},                        // bug
		{"Did you see 50 patients a day?", "I have forgotten the number", "Saw 50 patients a day.", true}, // bug
		{"Did you use SAP?", "I did it by hand", "Used SAP for invoices.", true},                          // bug
		{"Did you use SAP?", "We had Excel", "Used SAP for invoices.", true},                              // bug
	})
}

// A clear yes is lost over a word that only looks like doubt.
func TestR65AAYesThatIsLost(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you see 50 patients a day?", "Yes, in the ward", "Saw 50 patients a day.", false},         // control
		{"Günde 50 hastaya baktınız mı?", "Evet ama daha az", "Günde 50 hastaya baktı.", true},          // control
		{"Günde 50 hastaya baktınız mı?", "Evet, sanırım", "Günde 50 hastaya baktı.", true},             // control
		{"Günde 50 hastaya baktınız mı?", "Bakmadım", "Günde 50 hastaya baktı.", true},                  // control
		{"Did you see 50 patients a day?", "Yes, in the medical ward", "Saw 50 patients a day.", false}, // bug
		{"Did you write 5 posts a week?", "Yes, for social media", "Wrote 5 posts a week.", false},      // bug
		{"Günde 50 hastayı aradınız mı?", "Evet, randevu hatırlatmak için", "Günde 50 hastayı aradı.", false},
		{"30 öğrenciye ders verdiniz mi?", "Evet, not da verdim", "30 öğrenciye ders verdi.", false},
		{"30 öğrenciye ders verdiniz mi?", "Evet, yoklama da aldım", "30 öğrenciye ders verdi.", false},
	})
}

// A figure of something else in the answer takes the confirmed one away.
func TestR65AAnotherFigureBesideTheYes(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Did you see 50 patients a day?", "Yes, for two years", "Saw 50 patients a day.", true},  // since R66: any figure of the answer
		{"Did you see 50 patients a day?", "Yes, about 20", "Saw 50 patients a day.", true},       // control: R64A-4
		{"Did you see 50 patients a day?", "Yes, about 20", "Saw 20 patients a day.", false},      // control
		{"Did you see 50 patients a day?", "Yes, for 2 years", "Saw 50 patients a day.", true},    // since R66: any figure of the answer
		{"Günde 50 hastaya baktınız mı?", "Evet, 2 yıl boyunca", "Günde 50 hastaya baktı.", true}, // since R66: any figure of the answer
		{"Did you work with ISO 9001?", "Yes, in 2 plants", "Worked with ISO 9001.", false},       // bug
	})
}

// The currency of the question goes to figures that have another one, or none.
func TestR65ACurrencyOfTheQuestion(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Aylık kaç TL satış yaptınız?", "150.000", "Aylık 150.000 TL satış yaptı.", false},                           // control: R64A-5
		{"Aylık kaç TL satış yaptınız?", "150.000 dolar", "Aylık 150.000 dolar satış yaptı.", false},                  // control
		{"Aylık satışınız ne kadardı?", "150.000 dolar", "Aylık 150.000 TL satış yaptı.", true},                       // control
		{"Aylık kaç TL satış yaptınız?", "150.000 dolar", "Aylık 150.000 TL satış yaptı.", true},                      // bug
		{"Gider kaç TL'den kaç TL'ye düştü?", "5.000'den 3.000'e", "Gideri 5.000 TL'den 3.000 TL'ye düşürdü.", false}, // bug
	})
}

// "What the profile states now", for a question that had no answer before, or has none now.
func TestR65APayAfterAKeptPackage(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, was, is string
		local         bool
		want          string
	}{
		{"control: changed, call fails", "40.000 TL", "60.000 TL", false, "60.000 TL"},
		{"control: removed, call fails", "40.000 TL", "", false, ""},
		{"control: changed, local", "40.000 TL", "60.000 TL", true, "60.000 TL"},
		{"stated for the first time, call fails", "", "60.000 TL", false, "60.000 TL"},
		{"removed, local", "40.000 TL", "", true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, id, r, p := r64bPackage(t)
			gen := func() *View {
				v, err := e.Generate(ctx, id, "en", "", nil)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
			p.Preferences.SalaryExpectation = c.was
			p.Answers = []profile.Answer{}
			if got := r64bAnswer(gen(), QSalary); got != c.was {
				t.Fatalf("setup: %q", got)
			}
			p.Preferences.SalaryExpectation = c.is
			var v *View
			var err error
			if c.local {
				v, err = e.GenerateLocal(ctx, id, "en", "")
			} else {
				r.fail["apply_answers"] = true
				v = gen()
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := r64bAnswer(v, QSalary); got != c.want {
				t.Errorf("salary = %q, want %q (stale=%v)", got, c.want, v.Stale)
			}
		})
	}
}

// Neighbours of the rules above.
func TestR65AMoreAnswers(t *testing.T) {
	r64aFlagged(t, []r65aRow{
		{"Günde 50 hastaya bakıyor muydunuz?", "Bakıyordum", "Günde 50 hastaya baktı.", true}, // a form not read: asked again
		{"Did you see 50 patients a day?", "Yes, no problem", "Saw 50 patients a day.", false},
		{"Did you see 50 patients a day?", "Yes, not only there", "Saw 50 patients a day.", false},
		{"Did you see 50 patients a day?", "Yes, but not that many", "Saw 50 patients a day.", true},
		{"Did you see 50 patients a day?", "Yes, in 2023", "Saw 50 patients a day.", true}, // since R66: any figure of the answer
		{"Did you do it for 5 years?", "Yes, for 2 years", "Did it for 5 years.", true},
		{"Did you see 50 patients a day?", "Yes, 20 patients", "Saw 50 patients a day.", true},
		{"Aylık 100.000 TL satış yaptınız mı?", "Evet, 150.000 dolar", "Aylık 150.000 TL satış yaptı.", true},
	})
}
