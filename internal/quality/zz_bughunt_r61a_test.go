// file: internal/quality/zz_bughunt_r61a_test.go
package quality

import "testing"

// feeOthers takes "if you want", "those who want" for a warning against others.
func TestR61ADemandAfterIfYouWant(t *testing.T) {
	r60aCheck(t, map[string]bool{
		"Pay the registration fee of $50, other offers are scams.":                                        true,  // control
		"If someone tells you to transfer money, pay a training fee, it is a scam.":                       false, // control
		"If you want this job, pay the registration fee of $50 today, other offers are scams.":            true,
		"If you want to start right away, please send the application fee of $30, other sites are scams.": true,
		"Those who want to apply, pay the registration fee of $50, other offers are scams.":               true,
	})
}

// The telephone as the means, in its other cases.
func TestR61ADailyMoneyWithYourTelephone(t *testing.T) {
	r60aCheck(t, map[string]bool{
		"Telefonundan günlük 2.000 TL kazanç elde et!":                     true,  // control
		"Telefon satış danışmanı, günlük 1.500 TL kazanç, SGK ilk günden.": false, // control
		"Telefonunla günlük 2.000 TL kazanç!":                              true,
		"Telefonunuzla günlük 2.000 TL kazanç fırsatı":                     true,
		"Cep telefonuyla günlük 1.500 TL kazanç":                           true,
		"Telefonunu kullanarak günlük 1.500 TL kazanç":                     true,
	})
}
