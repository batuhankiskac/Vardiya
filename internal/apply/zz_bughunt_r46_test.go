package apply

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestR46RatioOfUnrelatedNumbers(t *testing.T) {
	apxClean(t, [][2]string{
		{"Grew sales from 100 to 200 units", "Doubled sales from 100 to 200 units."}, // control
		{"Satışları 100'den 200'e çıkardı", "Doubled sales."},                        // control
	})
	apxFlagged(t, [][2]string{
		{"Managed 3 shops", "Halved the waiting time."}, // control
		{"Trained 5 waiters and served 10 tables a day", "Doubled sales."},
		{"5 garson eğitti, günde 10 masaya baktı", "Satışları ikiye katladı."},
		{"Managed 3 shops with 6 employees", "Halved the waiting time."},
	})
}

func TestR46OwnClassWithField(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	p := &profile.Profile{Education: []profile.Education{{School: "Ankara Üniversitesi", Field: "Hemşirelik", Degree: "Lisans", Start: "2024-09", End: "2028-06"}}}
	profile.Normalize(p)
	if c, ok := profile.ClassYearAt(p, now); c != 3 {
		t.Fatal(c, ok)
	}
	st := grounding.StatedBy(p, now)
	for _, s := range []string{
		"3. sınıf öğrencisiyim.", // control
		"3. sınıf hemşirelik öğrencisiyim.",
		"3. sınıf bilgisayar mühendisliği öğrencisiyim.",
		"3. sınıf lisans öğrencisiyim.",
		"3. sınıf hemşirelik öğrencisisin.",
		"3. sınıftasın.",
		"3. sınıftayım ve yarı zamanlı çalışmak istiyorum.",
	} {
		if n := grounding.NumbersIn(st.WithoutYears(s)); len(n) > 0 {
			t.Errorf("%q: %v", s, n)
		}
	}
	if n := grounding.NumbersIn(st.WithoutYears("3. sınıfta okuyan öğrencilere ders verdim.")); len(n) == 0 {
		t.Error("the class of pupils is not flagged")
	}
	if n := grounding.NumbersIn(st.WithoutYears("2. sınıf hemşirelik öğrencisiyim.")); len(n) == 0 { // control
		t.Error("another year is not flagged")
	}
}

func TestR46Nationalities(t *testing.T) {
	apxClean(t, [][2]string{
		{"Almanya'ya ihracat yaptı", "Exported goods to Germany."}, // control
		{"Suriye'ye yardım götürdü", "Delivered aid to Syria."},    // control
		{"Suriyeli öğrencilere ders verdi", "Taught Syrian students."},
		{"Taught Syrian students", "Okulda Suriyeli öğrencilere ders verdi."},
		{"Avusturyalı müşterilere hizmet verdi", "Served Austrian customers."},
		{"Belçikalı firmalara satış yaptı", "Sold to Belgian companies."},
		{"Mısırlı turistlere rehberlik yaptı", "Guided Egyptian tourists."},
		{"Suudi müşterilere satış yaptı", "Sold to Saudi customers."},
		{"Katarlı müşterilere hizmet verdi", "Served Qatari customers."},
		{"Birleşik Arap Emirlikleri'nde çalıştı", "Worked in the Emirates."},
	})
	apxFlagged(t, [][2]string{{"Öğrencilere ders verdi", "Taught Syrian students."}}) // control
}

func TestR46ShortCountryNames(t *testing.T) {
	apxClean(t, [][2]string{{"Exported goods to the UK", "İngiltere'ye ihracat yaptı."}}) // control
	apxFlagged(t, [][2]string{
		{"Upgraded office PCs", "Supported customers in England."}, // control
		{"Upgraded office PCs to 16 GB RAM", "Supported customers in England."},
		{"Customers rated us best in class", "Served customers in the USA."},
	})
}
