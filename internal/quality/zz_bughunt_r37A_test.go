package quality

import (
	"testing"
	"time"
)

// From round 36: "online" right behind an hourly wage made the posting of an
// online tutor suspicious; only money per day or week is a promise.
func TestBughuntR37AOnlineTutor(t *testing.T) {
	for _, c := range []struct {
		want bool
		text string
	}{
		{false, "Teach English to children and earn $20 per hour online."},
		{false, "Tutors earn $25 an hour online, on a schedule of their choice."},
		{true, "Earn $500 per day online!"},
		{true, "Earn $1000 a week online, no skills required."},
		{true, "Earn $90 per hour working online."},
		{true, "Earn $50 per hour from home."},
	} {
		got := false
		for _, f := range Assess(Job{Title: "English tutor", Company: "Acme", URL: "https://acme.example/1", Description: c.text}, time.Now()) {
			got = got || f.Code == CodeSuspicious
		}
		if got != c.want {
			t.Errorf("suspicious = %v, want %v: %s", got, c.want, c.text)
		}
	}
}
