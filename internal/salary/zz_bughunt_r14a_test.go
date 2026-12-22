package salary

import "testing"

func TestBughuntR14APaidWeekly(t *testing.T) {
	for in, want := range map[string]string{
		"$52,000 paid weekly":                     Year,
		"£30,000 (paid weekly)":                   Year,
		"€45,000 - €52,000 (paid weekly)":         Year,
		"£30,000 per annum, paid weekly":          Year,
		"£30,000 per annum paid weekly":           Year,
		"Annual salary: £30,000 (paid weekly)":    Year,
		"Annual base salary: £30,000 paid weekly": Year,
		"$25 paid weekly, hourly rate":            Hour,
		"$25 (paid weekly)":                       Hour,
		"£500 paid weekly":                        Week,
		"£500 pw":                                 Week,
		"£500 p/w":                                Week,
		"Weekly pay range: $900 - $1,100":         Week,
		"30.000 TL (haftalık 45 saat)":            Month,
		"30.000 TL (haftalık izin 1 gün)":         Month,
	} {
		r, ok := Parse(in)
		if !ok || r.Period != want {
			t.Errorf("%q: %+v ok=%v, want %s", in, r, ok, want)
		}
	}
}
