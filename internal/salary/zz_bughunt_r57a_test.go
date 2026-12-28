package salary

import "testing"

// "Semi-monthly" is how often it is paid when the amount has a period of its own.
func TestR57AHourlyWagePaidSemiMonthly(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
		period string
	}{
		{"$28.50 per hour, paid semi-monthly", 28.5, 28.5, "hour"}, // control
		{"Semi-monthly salary: 2500 USD", 0, 0, ""},                // control
		{"2500 USD (semi-monthly)", 0, 0, ""},                      // control
		{"Semi-monthly pay: $28.50 per hour", 28.5, 28.5, "hour"},
		{"Bi-monthly pay $25 - $30 per hour", 25, 30, "hour"},
		{"Paid semi-monthly: $25/hr", 25, 25, "hour"},
		{"Pay frequency: semi-monthly $28 per hour", 28, 28, "hour"},
	} {
		if r, _ := Parse(c.text); r.Min != c.lo || r.Max != c.hi || r.Period != c.period {
			t.Errorf("%q = %v-%v per %q, want %v-%v per %q", c.text, r.Min, r.Max, r.Period, c.lo, c.hi, c.period)
		}
	}
}

// A level and its wage is no range from the number of the level.
func TestR57AWageBehindALevel(t *testing.T) {
	for _, c := range []struct {
		text   string
		lo, hi float64
	}{
		{"Entry level 5 - 10 USD per hour", 5, 10},           // control
		{"Entry level 7 - 15 USD per hour", 7, 15},           // control
		{"Entry level 2 - 12.08 GBP per hour", 12.08, 12.08}, // control
		{"Entry level 2 - 12 GBP per hour", 12, 12},          // control
		{"Entry level 3 - 15 USD per hour", 15, 15},
		{"Entry level 4 - 18 USD per hour", 18, 18},
		{"Senior level 5 - 25 USD per hour", 25, 25},
	} {
		if r, _ := Parse(c.text); r.Min != c.lo || r.Max != c.hi {
			t.Errorf("%q = %v-%v, want %v-%v", c.text, r.Min, r.Max, c.lo, c.hi)
		}
	}
}
