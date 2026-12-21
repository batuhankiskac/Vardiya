package quality

import "testing"

// The usual fraud notice lists several things, so commas stand between the
// negation and the fee.
func TestBughuntR8AFraudNoticeFlagged(t *testing.T) {
	for _, d := range []string{
		"Şirketimiz işe alım sürecinin hiçbir aşamasında adaylardan kayıt ücreti, eğitim ücreti veya depozito talep etmemektedir.",
		"Adaylarımızdan eğitim ücreti, kayıt ücreti gibi ödemeler talep edilmemektedir.",
		"We will never ask for payment, bank details or an application fee.",
		"We do not charge a registration fee, training fee, or processing fee at any stage.",
		"Acme will never ask you to purchase equipment, make an upfront payment, or share your bank details.",
		"Eğitim bedeli, şirketimiz tarafından karşılanmaktadır.",
	} {
		if f, ok := suspicious(Job{Title: "Mühendis", Company: "X", Description: d}); ok {
			t.Errorf("flagged: %s\n\t%v", d, f)
		}
	}
}

func TestBughuntR8AFeeToCompanyAccountPasses(t *testing.T) {
	d := "Başvuru için şirket hesabına 500 TL kayıt ücreti ödenmelidir."
	if _, ok := suspicious(Job{Title: "Ofis Elemanı", Company: "X", Description: d}); !ok {
		t.Errorf("not flagged: %s", d)
	}
}
