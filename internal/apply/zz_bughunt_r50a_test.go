// file: internal/apply/zz_bughunt_r50a_test.go
package apply

import "testing"

// "third-party" and "second-line" are names, not amounts: they must not support
// "3" and "2" in a CV.
func TestR50OrdinalsSupportNoCount(t *testing.T) {
	apxFlagged(t, [][2]string{
		{"Integrated payment APIs", "Integrated 3 payment APIs."},                  // control
		{"Taught fourth grade reading", "Taught 3rd grade reading to 5 children."}, // control
		{"Integrated third-party payment APIs", "Integrated 3 payment APIs."},
		{"Provided second line support to stores", "Provided support to 2 stores."},
		{"Led the first migration of stores to the cloud", "Led 1 migration of stores in 1 week."},
		{"İkinci vardiyada kasada çalıştım", "Kasada 2 yıl çalıştım."},
	})
	apxClean(t, [][2]string{
		{"Integrated three payment APIs", "Integrated 3 payment APIs."},                      // control
		{"Sekizinci sınıf öğrencilerine ders verdim", "8. sınıf öğrencilerine ders verdim."}, // control, fixed by round 49
	})
}
