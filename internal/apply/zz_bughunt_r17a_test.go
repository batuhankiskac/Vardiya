package apply

import "testing"

// Regression of AP-35: sameWords never finds a word that starts with a phrase of
// two words, so "head of" is always accepted.
func TestBughuntR17AHeadOfFlagged(t *testing.T) {
	for _, f := range r15cBullet(t, "Sorted parcels in the warehouse", "Worked as head of the warehouse") {
		if f.Kind == FlagInflation {
			return
		}
	}
	t.Error("an invented \"head of\" is not flagged")
}
