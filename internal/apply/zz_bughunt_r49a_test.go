// file: internal/apply/zz_bughunt_r49a_test.go
package apply

import "testing"

// "Polish" at the start of a bullet is what a cleaner or a waiter does.
func TestR49PolishAsAVerbInABullet(t *testing.T) {
	apxClean(t, [][2]string{{"• Polish customers and suppliers", "Served customers in Poland."}}) // control
	apxFlagged(t, [][2]string{
		{"• Polished glassware and cutlery", "Worked at a restaurant in Poland."}, // control
		{"• Polish glassware and cutlery before service", "Worked at a restaurant in Poland."},
		{"- Polish floors daily", "Worked at a hotel in Poland."},
	})
}
