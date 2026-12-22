package sources

import "testing"

// The SQL date and time, common in JSON feeds, is dropped; without the seconds
// or with a "T" it is read.
func TestBughuntR16CDeclSQLTime(t *testing.T) {
	for _, s := range []string{"2027-01-15 10:00:00", "2027-01-15T10:00:00+0000"} {
		if got := declTime(s, ""); got != "2027-01-15T10:00:00Z" {
			t.Errorf("declTime(%q) = %q", s, got)
		}
	}
}
