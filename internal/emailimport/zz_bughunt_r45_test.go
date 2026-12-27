package emailimport

import "testing"

func TestR45OfferToCome(t *testing.T) {
	for _, c := range [][3]string{
		{"", "Offer", "Our HR team will send you an offer shortly."}, // control
		{"", "Offer", "We will send your offer letter next week."},
		{"", "Next steps", "We will send you your offer letter next week."},
		{"", "Offer", "You will receive an offer letter within a few days."},
		{"", "Süreç", "Teklifiniz onay aşamasında, onaylandığında sizinle paylaşılacaktır."},
		{"", "Süreç", "Teklifimizi hafta sonuna kadar iletmeyi planlıyoruz."},
		{"interview", "Mülakat", "5 Ocak saat 10:00'da sizinle son bir görüşme yapmak istiyoruz."},                         // control
		{"interview", "Mülakat", "Teklif aşamasından önce sizinle 5 Ocak saat 10:00'da son bir görüşme yapmak istiyoruz."}, // regression
		{"interview", "Mülakat", "Teklif sürecine geçmeden önce sizi 5 Ocak saat 10:00'da mülakata davet ediyoruz."},       // passes
		{"interview", "Görüşme", "Teklif aşamasına geçmeden sizinle 5 Ocak saat 10:00'da yüz yüze görüşmek istiyoruz."},
		{"offer", "Teklif", "Tebrikler, sizinle çalışmak istiyoruz. Teklifimizi ekte bulabilirsiniz."},            // control
		{"offer", "Offer", "Congratulations! Your job offer is now being sent through DocuSign. Please sign it."}, // regression
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: c[1], Text: c[2]})
		if string(r.Kind) != c[0] {
			t.Errorf("%q | %q is %q, want %q", c[1], c[2], r.Kind, c[0])
		}
	}
}
