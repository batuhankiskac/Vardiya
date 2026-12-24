package quality

import (
	"testing"
	"time"
)

// Entry-level jobs state an hourly wage and "no experience needed"; that is no
// promise of quick money.
func TestBughuntR35CHourlyWageIsHonest(t *testing.T) {
	for _, c := range []struct {
		want bool
		text string
	}{
		{false, "Line cook. No experience needed, we train you! Earn $18/hr plus tips."},
		{false, "No experience required. Pay: $17.50 - $19.00 per hour."},
		{false, "No experience required, $42,000 per year plus benefits."},
		{false, "Our drivers earn 13.50 per hour. Apply online."},
		{false, "Baristas earn $16 an hour, or $17 per hour on Sundays. Apply online today."},
		{false, "Warehouse. No experience needed. $18.50 an hour, paid weekly."},
		{true, "No experience needed! Earn $500 a day."},
		{true, "No experience required. Make money: $2,000 weekly."},
		{true, "Earn $300 per day from home."},
		{true, "Earn $90 per hour working online."},
		{true, "No experience needed, earn $4000 from home."},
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
