package apply

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestR47RatioStatedAsAChange(t *testing.T) {
	apxClean(t, [][2]string{
		{"Grew sales from 100 to 200 units", "Doubled sales."},          // control
		{"Increased conversion from 20% to 40%", "Doubled conversion."}, // flagged before round 46 too
		{"Grew from 100 active users to 200 active users", "Doubled active users."},
		{"100 aktif kullanıcıdan 200 aktif kullanıcıya çıkardı", "Aktif kullanıcıları ikiye katladı."},
		{"Ciroyu 2 milyon TL'den 4 milyon TL'ye çıkardı", "Ciroyu ikiye katladı."},
	})
	apxFlagged(t, [][2]string{{"Trained 5 waiters and served 10 tables a day", "Doubled sales."},
		{"Managed 5 cooks and often 10 waiters", "Doubled sales."}, {"Kept 5 beds in the garden 10 years", "Doubled the garden."}}) // control
}

func TestR47VerbIsNoCountry(t *testing.T) {
	apxFlagged(t, [][2]string{
		{"Cleaned floors and silverware", "Worked at a hotel in Poland."}, // control
		{"Polished floors and silverware", "Worked at a hotel in Poland."},
		{"Yerleri cilaladı, polished the silverware", "Polonya'da bir otelde çalıştı."},
	})
}

func TestR47OwnClassYear(t *testing.T) {
	now := time.Now()
	p := apxProfile("Hastalara baktı")
	start := now.AddDate(-2, 0, 0)
	if now.Month() < 9 {
		start = now.AddDate(-3, 0, 0)
	}
	p.Education = []profile.Education{{School: "Ankara Üniversitesi", Field: "Hemşirelik", Degree: "Lisans", Start: start.Format("2006") + "-09", End: start.AddDate(4, 0, 0).Format("2006") + "-06"}}
	profile.Normalize(p)
	if c, _ := profile.ClassYearAt(p, now); c != 3 {
		t.Fatal("class", c)
	}
	for _, s := range []string{
		"3. sınıfta okuyorum.", // control
		"3. sınıfta okuduğum için yarı zamanlı çalışmak istiyorum.",
		"Üniversitede 3. sınıfta okuyup aynı zamanda çalışıyorum.",
		"Ankara Üniversitesi'nde 3. sınıfta hemşirelik okuyan biriyim.", // flagged before round 46 too
	} {
		if fl := apxLetter(p, s); len(fl) > 0 {
			t.Errorf("%q flagged %v", s, fl)
		}
	}
	if fl := apxLetter(p, "2. sınıfta okuyorum."); len(fl) == 0 { // control
		t.Error("another year is not flagged")
	}
}
