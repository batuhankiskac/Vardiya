package insights

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/salary"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestSalaryReport(t *testing.T) {
	yes := true
	rows := []store.InsightRow{
		{ID: 1, RoleCategory: "software", City: "İstanbul"},
		{ID: 2, RoleCategory: "software", City: "İstanbul"},
		{ID: 3, RoleCategory: "software", City: "Ankara"},
		{ID: 4, RoleCategory: "software", City: "Ankara"},
		{ID: 5, RoleCategory: "software", City: ""},
		{ID: 6, RoleCategory: "healthcare", City: "İzmir"},
		{ID: 7, RoleCategory: "healthcare", City: "İzmir", Closed: true},
		{ID: 8, RoleCategory: "software", City: "İstanbul"}, // no pay
	}
	pay := map[int64]store.SalaryRow{
		1: {ID: 1, Min: 40000, Max: 60000, Currency: salary.TRY, Period: salary.Month},            // mid 50k
		2: {ID: 2, Min: 600000, Max: 600000, Currency: salary.TRY, Period: salary.Year},           // 50k
		3: {ID: 3, Min: 40000, Max: 40000, Currency: salary.TRY, Period: salary.Month, Net: &yes}, // 50k gross-eq
		4: {ID: 4, Min: 70000, Max: 70000, Currency: salary.TRY, Period: salary.Month},
		5: {ID: 5, Min: 60, Max: 60, Currency: salary.USD, Period: salary.Hour},        // 11.7k USD/mo
		6: {ID: 6, Min: 45, Max: 45, Currency: salary.TRY, Period: salary.Month},       // implausible
		7: {ID: 7, Min: 50000, Max: 50000, Currency: salary.TRY, Period: salary.Month}, // closed: out of scope
	}
	rep := Salary(rows, pay, ScopeAll, nil, 0)
	if rep.Jobs != 7 || rep.WithPay != 6 || rep.Used != 5 || rep.Dropped != 1 || rep.NetConverted != 1 {
		t.Fatalf("counts: %+v", rep)
	}
	if len(rep.ByRole) != 1 || rep.ByRole[0].Key != "software" || rep.ByRole[0].Count != 4 {
		t.Fatalf("by role: %+v", rep.ByRole)
	}
	g := rep.ByRole[0]
	if g.Median != 50000 || !g.HasIQR || g.Min != 50000 || g.Max != 70000 || len(g.Jobs) != 4 || g.Jobs[0].Monthly != 70000 {
		t.Errorf("software group: %+v", g)
	}
	if len(rep.ByCity) != 2 || rep.ByCity[0].Count != 2 { // İstanbul, Ankara; the "" city is skipped
		t.Errorf("by city: %+v", rep.ByCity)
	}
	if len(rep.Foreign) != 1 || rep.Foreign[0].Currency != salary.USD || rep.Foreign[0].Median != 11700 {
		t.Errorf("foreign: %+v", rep.Foreign)
	}
}

func TestPercentile(t *testing.T) {
	v := []float64{10, 20, 30, 40}
	if percentile(v, 0.5) != 25 || percentile(v, 0.25) != 18 || percentile(v, 0.75) != 33 {
		t.Errorf("%v %v %v", percentile(v, 0.25), percentile(v, 0.5), percentile(v, 0.75))
	}
}
