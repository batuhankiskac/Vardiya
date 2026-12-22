package quality

import "testing"

// Wrong in both versions: ordinary wording of honest postings.
func TestBughuntR18BHonestPostings(t *testing.T) {
	for _, d := range []string{
		"Maaşlar her ayın 5'inde banka hesabına yatırılır.",
		"Maaşınız IBAN hesabınıza yatırılacaktır.",
		"Gişede para yatırma, çekme ve havale işlemleri.",
		"Otel resepsiyonunda depozito ve ödeme işlemlerini takip etmek.",
		"We are building a Bitcoin payments platform.",
		"Training fee is covered by the company.",
	} {
		if f, ok := suspicious(Job{Title: "Eleman", Company: "Acme", URL: "https://a.example/1", ApplyURL: "https://a.example/2", Description: d}); ok {
			t.Errorf("%q flagged: %s", d, f.Detail)
		}
	}
}
