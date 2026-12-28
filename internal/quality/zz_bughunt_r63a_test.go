package quality

import "testing"

// The last line of a posting often has no full stop. sentenceEnd then falls back to the
// mark before the closing quote.
func TestR63AWarningWithoutAFullStop(t *testing.T) {
	r60aCheck(t, map[string]bool{
		`"Kayıt ücreti yatırın" diyen dolandırıcılara itibar etmeyin`:   false, // control: no mark
		`"Kayıt ücreti yatırın!" diyen dolandırıcılara itibar etmeyin.`: false, // control: R62A-8
		`Kayıt ücreti yatırın, diğer ilanlar dolandırıcıdır`:            true,  // control
		`"Kayıt ücreti yatırın!" diyen dolandırıcılara itibar etmeyin`:  false,
	})
}
