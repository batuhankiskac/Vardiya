package quality

import "testing"

// Demands the first fix of R60A-7 still missed, and a teacher's wage.
func TestR60DemandsBesideAWarning(t *testing.T) {
	r60aCheck(t, map[string]bool{
		"You must pay the registration fee of $50, other offers are scams.":                      true,
		"Kayıt ücreti 500 TL yatırmanız gerekmektedir, başka ilanlara itibar etmeyin.":           true,
		"Kayıt ücreti yatırmanız gerektiğini söyleyen dolandırıcılara itibar etmeyin.":           false,
		"Eğitim ücreti ders başladıktan sonra eğitmene ödenir.":                                  false,
		"We never ask you to pay a registration fee; whoever does is a scam.":                    false,
		"Bizden aradığını söyleyip “kayıt ücreti gönderin” diyen dolandırıcılara dikkat ediniz.": false,
	})
}
