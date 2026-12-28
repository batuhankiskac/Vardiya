package quality

import "testing"

// feeQuoted may start with the "!" or "." of the quoted demand, but ordersFee gets the
// sentence cut at that sign.
func TestR62AQuotedDemandWithItsMark(t *testing.T) {
	r60aCheck(t, map[string]bool{
		`"Kayıt ücreti yatırın" diyen dolandırıcılara itibar etmeyin.`:  false, // control
		`Kayıt ücreti yatırın, diğer ilanlar dolandırıcıdır.`:           true,  // control
		`"Kayıt ücreti yatırın!" diyen dolandırıcılara itibar etmeyin.`: false,
		`"Kayıt ücreti yatırın." diyen dolandırıcılara itibar etmeyin.`: false,
	})
}
