package emailimport

import (
	"testing"
)

func TestR44OfferToCome(t *testing.T) {
	for _, c := range [][2]string{
		{"Teklif", "Merhaba, maaş beklentinizi iletirseniz teklifimizi hazırlayıp size ileteceğiz."},
		{"Süreç hakkında", "Referans kontrolünün ardından size teklifimizi ileteceğiz."},
		{"Teklif süreci", "Merhaba Ayşe Hanım, teklifinizi hazırlıyoruz, en kısa sürede paylaşacağız."},
		{"Belgeler", "Teklif aşamasına geçebilmemiz için son üç aylık maaş bordronuzu iletir misiniz?"},
		{"References", "Once we have received your references we will send you a formal offer."},
		{"Offer status", "Your offer letter is being drafted by HR."},
		{"Waiting list", "You have been placed on our reserve list. If the selected candidate declines, we will offer you the position."},
		{"Referral", "Your friend Ali has been offered a job at Acme. Thank you for referring him."},
	} {
		if r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: c[0], Text: c[1]}); ok && r.Kind == ResponseOffer {
			t.Errorf("offer: %s | %s", c[0], c[1])
		}
	}
	for _, c := range [][2]string{ // must stay offers (pass today)
		{"Teklifimiz", "Merhaba, teklifimizi ekte bulabilirsiniz. Aylık net 45.000 TL. Dönüşünüzü bekliyoruz."},
		{"Offer of employment", "I am pleased to offer you the post of Staff Nurse, subject to satisfactory references."},
		{"Teklif", "Size teklif yapmaktan mutluluk duyarız, sözleşmeyi Pazartesi göndereceğiz."},
		{"İş teklifi", "Size iş teklifimiz var, detayları telefonda ileteceğiz."},
		{"Teklifimiz", "Teklifimizi kabul etmeniz durumunda sözleşmeyi göndereceğiz. Aylık ücret 60.000 TL."},
		{"Offer", "The position of Barista has been offered to you. Please reply by Friday."},
		{"Teklif mektubu", "Teklif mektubumuzu ekte iletiyoruz, yarın sizi arayacağız."},
	} {
		if r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: c[0], Text: c[1]}); r.Kind != ResponseOffer {
			t.Errorf("no offer: %s | %s", c[0], c[1])
		}
	}
}
