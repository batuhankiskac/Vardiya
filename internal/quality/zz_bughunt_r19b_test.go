package quality

import (
	"strings"
	"testing"
	"time"
)

// Fees that are asked for ("sus") against duties, perks and pay that use the
// same words ("ok"). Round 18 hid a fee when the pay, a deposit return or a
// bitcoin product was named close to it.
func TestBughuntR19BFeeCorpus(t *testing.T) {
	for line := range strings.Lines(r19bTexts) {
		want, text, ok := strings.Cut(strings.TrimSpace(line), "|")
		if !ok {
			continue
		}
		got := "ok"
		for _, f := range Assess(Job{Title: "Eleman", Company: "Acme", URL: "https://a.example/1", ApplyURL: "https://a.example/2", Description: text}, time.Now()) {
			if f.Code == CodeSuspicious {
				got = "sus"
			}
		}
		if got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

const r19bTexts = `
sus|Eğitim ücreti 2.000 TL olup adaydan alınır.
sus|Kayıt ücreti 500 TL'dir.
sus|İşe başlamadan önce depozito yatırmanız gerekmektedir.
sus|Başvuru ücreti 250 TL hesabımıza yatırılmalıdır.
sus|Dosya masrafı olarak 300 TL alınmaktadır.
sus|IBAN'a 1.000 TL yatırın, işe başlayın.
sus|Ön ödeme yapmanız gerekir.
sus|A registration fee of $50 is required.
sus|You must pay for your own training.
sus|Send a security deposit before your first day.
sus|Payment is made in bitcoin only, buy bitcoin and forward it.
sus|You will receive gift cards and send us the codes.
sus|Evden para kazanmak isteyenler, günde 2 saat
sus|Pasif gelir fırsatı, sermaye gerekmez
sus|Eğitim ücreti maaşınızdan kesilir, depozito alınır.
sus|İşe girişte teminat bedeli 1.500 TL istenir, 3 ay sonra iade edilir.
sus|Kit satın almanız gerekir, maaşınız haftalık yatırılır.
sus|Maaşınız haftalık yatırılır, kayıt ücreti 400 TL'dir.
sus|Kayıt ücreti 400 TL'dir, maaşınız haftalık yatırılır.
sus|Maaş 45.000 TL, depozito 1.000 TL yatırılır.
sus|Primler ay sonunda yatırılır, başlangıç için depozito 2.000 TL.
sus|Para yatırma işlemi sonrası işe başlarsınız.
sus|Üniforma için depozito alınır, çıkışta depozito iade edilir.
sus|Depozito iade edilmez.
sus|Buy your own laptop before starting; reimbursement after 6 months.
sus|Wire transfer the processing fee to begin.
sus|Our network marketing team is growing.
sus|Training fee must be paid by the candidate.
sus|Training fee is $200, paid by bitcoin.
sus|Send the application fee via western union.
ok|Eğitim ücreti şirketimiz tarafından karşılanır.
ok|Eğitim ücreti devlet tarafından karşılanan kurslar
ok|Eğitim ücreti yoktur.
ok|Hiçbir aşamada kayıt ücreti talep edilmez.
ok|Adaylardan ücret talep edilmemektedir, başvuru ücreti alınmaz.
ok|Kasada para yatırma ve çekme işlemlerini yapmak
ok|Para çekme/yatırma işlemleri, müşteri hesap açılışı
ok|Banka gişesinde para yatırma işlemlerini gerçekleştirmek
ok|Müşterilerin para yatırma taleplerini karşılamak
ok|Depozito takibi yapmak, kira sözleşmelerini hazırlamak
ok|Kiracı depozitolarının takibi ve iadesi
ok|Depozito işlemlerini yürütmek
ok|Maaşlar her ayın 5'inde banka hesabına yatırılır.
ok|Ücretler ay sonunda banka hesabına yatırılmaktadır.
ok|Maaş ödemesi IBAN numaranıza yatırılır.
ok|Stajyer ücretleri banka hesabına yatırılır.
ok|SGK primleri tam yatırılır.
ok|Employees receive tuition support; the training fee is covered by the company.
ok|Exam and registration fee paid by us.
ok|We never ask for an application fee.
ok|There is no application fee.
ok|We do not charge any registration fee.
ok|Our company builds a bitcoin wallet used by millions.
ok|We are a Bitcoin exchange based in Istanbul.
ok|Experience with bitcoin and ethereum nodes is a plus.
ok|Design bitcoin mining hardware.
ok|Process wire transfer requests for corporate clients.
ok|Handle incoming and outgoing wire transfers and checks.
ok|Knowledge of wire transfer regulations
ok|Manage gift card programs for retail partners.
ok|Sell gift cards at the register.
ok|Perks: birthday gift card, home office budget
ok|Employees receive a holiday gift card.
ok|Process security deposits for tenants.
ok|Budget to buy your own equipment
ok|Fraud notice: Acme never asks candidates to pay an upfront fee or buy equipment.
ok|Piramit Otel resepsiyonist arıyor
ok|Yurt içi seyahat, konaklama ve eğitim ücreti desteği
ok|Eğitim ücretli izin hakkı
ok|Müşterilere ön ödeme ve taksit seçeneklerini anlatmak
ok|Tedarikçi ön ödeme takibi
sus|Pay the registration fee to our bitcoin wallet.
sus|Send $100 in bitcoin to start.
sus|Müşteri temsilcisi için kayıt ücreti 500 TL'dir.
sus|Kayıt ücreti banka hesabına yatırılır.
sus|Eğitim için 1.000 TL banka hesabına yatırılır.
sus|You need to buy gift cards for the manager.
sus|Depozito 2.000 TL, maaşınız IBAN'a yatırılır.
sus|Training fee 100 USD, our bitcoin platform is growing.
sus|Para yatırma şartı vardır.
sus|Piramit sistemi değil, ama ekip kurarak kazanırsın: network marketing
sus|Buy your own equipment.
ok|Para çekme ve para yatırma işlemleri
ok|Help customers buy bitcoin safely.
ok|Hesaplarına maaşları zamanında yatırılır
ok|Kursiyerlere günlük ücret ödenir, eğitim ücreti İŞKUR tarafından karşılanmaktadır.
`
