package quality

import (
	"testing"
	"time"
)

// From round 35: the promise of quick money was missed when the posting says
// "per day online" or writes the wage as "$500/day".
func TestBughuntR36AQuickMoney(t *testing.T) {
	for _, c := range []struct {
		want bool
		text string
	}{
		{true, "Earn $500 per day online!"},
		{true, "Earn $1000 a week online, no skills required."},
		{true, "No experience needed! Earn $1,500/week."},
		{true, "No experience required. Earn up to $500 / day."},
		{false, "Drivers earn $1,200 per week. Apply online now."},
		{false, "Baristas earn $16 per hour. Online applications only."},
		{false, "No experience needed. Earn $18.50/hr, 5 days per week."},
		{false, "No experience needed. Earn $42,000/year."},
	} {
		got := false
		for _, f := range Assess(Job{Title: "Team member", Company: "Acme", URL: "https://acme.example/1", Description: c.text}, time.Now()) {
			got = got || f.Code == CodeSuspicious
		}
		if got != c.want {
			t.Errorf("suspicious = %v, want %v: %s", got, c.want, c.text)
		}
	}
}
