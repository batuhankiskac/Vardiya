package quality

import "testing"

func TestBughuntR27DFees(t *testing.T) {
	for _, c := range []struct {
		want bool
		text string
	}{
		// the employer pays
		{false, "SRC ve psikoteknik eğitim ücreti firmamıza aittir."},
		{false, "Eğitim ücreti şirkete aittir."},
		{false, "We cover the DBS application fee."},
		{false, "Nurses must hold a licence; we reimburse the licence application fee."},
		{false, "Visa application fee covered by the hospital."},
		{true, "Eğitim ücreti adaya aittir."},
		{true, "We pay weekly, and you pay a training fee of $60."},
		// the work itself
		{false, "Emlak danışmanı: depozito ve kira ödemelerini takip etmek"},
		{false, "Ön ödeme ve fatura işlemlerini yürütmek."},
		{false, "Kursumuzun kayıt ücreti hakkında velilere bilgi vermek."},
		{false, "Kasadaki parayı banka hesabına yatırmak"},
		{false, "Vergi dairesine para yatırmak ve evrak takibi yapmak."},
		{false, "Property manager: collect security deposit payments from tenants."},
		{false, "Loan officer: explain the processing fee to borrowers."},
		{false, "Experience with Western Union and MoneyGram transfers is a plus (cashier)."},
		{false, "Western Union işlemlerini gerçekleştirmek"},
		{true, "İşe başlamak için hesabımıza para yatırmak gerekiyor."},
		{true, "Başvuru için depozito yatırmanız gerekir."},
		{true, "Send the fee via Western Union."},
		{true, "Kayıt için 500 TL'yi Western Union ile gönderin."},
		// what the employee gets
		{false, "New employees receive a starter kit with a mug and laptop."},
		{false, "You'll get $500 to buy equipment for your home office."},
		{true, "You need to buy a starter kit."},
		{true, "You must buy your own equipment from our supplier."},
	} {
		if _, got := suspicious(Job{Company: "Acme", Description: c.text}); got != c.want {
			t.Errorf("flagged %v, want %v: %s", got, c.want, c.text)
		}
	}
}
