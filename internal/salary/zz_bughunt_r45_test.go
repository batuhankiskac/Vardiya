package salary

import "testing"

type rev45 struct {
	text   string
	lo, hi float64 // lo 0: no amount expected
	period string
}

func rev45Check(t *testing.T, rows []rev45) {
	t.Helper()
	for _, c := range rows {
		r, ok := Parse(c.text)
		if c.lo == 0 {
			if ok {
				t.Errorf("%q: got %v-%v %s per %s, want no amount", c.text, r.Min, r.Max, r.Currency, r.Period)
			}
			continue
		}
		if !ok || r.Min != c.lo || r.Max != c.hi || r.Period != c.period {
			t.Errorf("%q: got %v-%v per %s (ok=%v), want %v-%v per %s", c.text, r.Min, r.Max, r.Period, ok, c.lo, c.hi, c.period)
		}
	}
}

func TestR45SharedThousands(t *testing.T) {
	rev45Check(t, []rev45{
		{"35.000-40.000 TL", 35000, 40000, Month}, // controls
		{"35-40 bin TL", 35000, 40000, Month},
		{"£12.50 - £14.75 per hour", 12.5, 14.75, Hour},
		{"35-40.000 TL", 35000, 40000, Month},
		{"Maaş: 45 - 60.000 TL net", 45000, 60000, Month},
		{"£30-35,000 per annum", 30000, 35000, Year},
		{"$120-150,000", 120000, 150000, Year},
	})
}

func TestR45BandNumber(t *testing.T) {
	rev45Check(t, []rev45{
		{"Band 5 £28,407", 28407, 28407, Year}, // controls
		{"Band 6: £37,338 to £44,962 per annum", 37338, 44962, Year},
		{"Band 6 - £37,338 to £44,962 per annum", 37338, 44962, Year},
		{"Grade 7 - £46,148", 46148, 46148, Year},
	})
}

func TestR45SmallForeign(t *testing.T) {
	rev45Check(t, []rev45{
		{"€800", 800, 800, Month}, // controls
		{"$25", 25, 25, Hour},
		{"€500 internship allowance", 500, 500, Month},
		{"€450 internship allowance", 450, 450, Month},
		{"Staj ücreti 400 €", 400, 400, Month},
		{"400 USD burs", 400, 400, Month},
	})
}

func TestR45Asgari(t *testing.T) {
	rev45Check(t, []rev45{
		{"Asgari ücret + prim", MinimumWageNetMonthly, MinimumWageNetMonthly, Month}, // controls
		{"Asgari ücret + yemek kartı", MinimumWageNetMonthly, MinimumWageNetMonthly, Month},
		{"Asgari ücret + 4.000 TL yol yemek", MinimumWageNetMonthly, MinimumWageNetMonthly, Month},
		{"Asgari ücret + 5.000 TL prim", MinimumWageNetMonthly, MinimumWageNetMonthly, Month},
		{"Asgari ücret + 5.000 TL", MinimumWageNetMonthly + 5000, MinimumWageNetMonthly + 5000, Month},
	})
}

func TestR45PerDuty(t *testing.T) {
	rev45Check(t, []rev45{
		{"Paket başı 60 TL", 0, 0, ""}, // controls
		{"Nöbet dahil 60.000 TL", 60000, 60000, Month},
		{"Nöbet başı 3.000 TL", 0, 0, ""},
		{"Vardiya başına 1.500 TL", 0, 0, ""},
		{"Ders başına 400 TL", 0, 0, ""},
	})
}

func TestR45SalaryBothSides(t *testing.T) {
	rev45Check(t, []rev45{
		{"40.000 TL'den 50.000 TL'ye kadar", 40000, 50000, Month},
		{"40.000'den 50.000 TL'ye kadar", 40000, 50000, Month},
		{"9-10.000 TL", 9000, 10000, Month},
		{"500 - 1.000 € aylık", 500, 1000, Month},
		{"$15 - $20 per hour", 15, 20, Hour},
		{"$250 per hour", 250, 250, Hour},
		{"Asgari ücret + 10 bin TL", MinimumWageNetMonthly + 10000, MinimumWageNetMonthly + 10000, Month},
		{"28.075,50 TL (asgari ücret)", 28075.5, 28075.5, Month},
		{"45.000 TL net maaş, asgari ücret üzeri SGK", 45000, 45000, Month},
		{"Ders saati 400 TL", 400, 400, Hour},
		{"60.000 TL maaş, nöbet başı 3.000 TL", 60000, 60000, Month},
	})
	for text, want := range map[string]string{"Net 42.000 TL (Brüt 55.000 TL)": "net", "Brüt 55.000 TL, net 42.000 TL": "gross", "55.000 TL brüt (42.000 TL net)": "gross", "42.000 TL": ""} {
		r, _ := Parse(text)
		got := ""
		if r.Net != nil {
			got = map[bool]string{true: "net", false: "gross"}[*r.Net]
		}
		if got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}
