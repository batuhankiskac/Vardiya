package insights

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/salary"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR45PrefsCity(t *testing.T) {
	rows := []store.InsightRow{{ID: 1, City: "İstanbul", Country: "TR"}, {ID: 2, City: "Ankara", Country: "TR"}}
	for _, want := range []string{"İstanbul", "Kadıköy / İstanbul", "Istanbul, Turkey"} { // first = control
		got := SelectJobs(rows, ScopePrefs, &profile.Preferences{Cities: []string{want}}, 0)
		if len(got) != 1 || got[0].ID != 1 {
			t.Errorf("wanted city %q: %d jobs, want the one in İstanbul", want, len(got))
		}
	}
}

func TestR45NetGross(t *testing.T) {
	for _, s := range []string{"Net 42.000 TL", "Net 42.000 TL (Brüt 55.000 TL)"} { // first = control
		p, _ := salary.Parse(s)
		rep := Salary([]store.InsightRow{{ID: 1, RoleCategory: "x"}}, map[int64]store.SalaryRow{1: {ID: 1, Min: p.Min, Max: p.Max, Currency: p.Currency, Period: p.Period, Net: p.Net}}, ScopeAll, nil, 0)
		if m := rep.ByRole[0].Median; m != 52500 {
			t.Errorf("%s: gross-equivalent %v, want 52500", s, m)
		}
	}
}
