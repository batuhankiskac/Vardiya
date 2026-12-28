package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR85AMails(t *testing.T) {
	const tr = " Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı."
	const en = r75aNo + "Head Nurse position. "
	const d = "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz "
	R, I := model.StateRejected, model.StateInterview
	r73aMails(t, r74aMail{
		{"control: zaman ayırdığınız için", "Hemşire", d + "ve zaman ayırdığınız için teşekkür ederiz." + tr, R},
		{"control: mülakat için zaman ayırdığınız için", "Hemşire", d + "ve mülakat için zaman ayırdığınız için teşekkür ederiz." + tr, R},
		{"control: seçmek için bağlantı", "Hemşire", d + "ve uygun saati seçmek için bağlantıya tıklayınız." + tr, I},
		{"görüşmek için zaman ayırdığınız için", "Hemşire", d + "ve bizimle görüşmek için zaman ayırdığınız için teşekkür ederiz." + tr, R},
		{"tanışmak için geldiğiniz için", "Hemşire", d + "ve ekibimizle tanışmak için geldiğiniz için teşekkür ederiz." + tr, R},
		{"olumlu yanıt, görüşmek için", "Hemşire", "Hemşire pozisyonu için mülakat davetimize olumlu yanıt verdiğiniz ve bizimle görüşmek için zaman ayırdığınız için teşekkür ederiz." + tr, R},
		{"virgüllü", "Hemşire", d[:len(d)-1] + ", zaman ayırdığınız ve ilginiz için teşekkür ederiz." + tr, R},
		{"control: için görüşmeniz yapılacaktır", "Hemşire", d + "ve uygun saati onaylamanız için görüşmeniz 5 Ocak saat 10.00'da yapılacaktır." + tr, I},
		{"bildirdiğiniz için görüşmeniz yapılacak", "Hemşire", d + "ve uygun saati bildirdiğiniz için görüşmeniz 5 Ocak saat 10.00'da yapılacaktır." + tr, I},
		{"control: bildirdiğiniz için takvim", "Hemşire", d + "ve uygun saati bildirdiğiniz için teşekkür ederiz." + tr, R},
		{"control: will appreciate", "Nurse", en + "We will appreciate you accepting our invitation to an interview for the Nurse position by Friday.", I},
		{"will greatly appreciate", "Nurse", en + "We will greatly appreciate you accepting our invitation to an interview for the Nurse position by Friday.", I},
		{"we'll really appreciate", "Nurse", en + "We'll really appreciate you accepting our invitation to an interview for the Nurse position by Friday.", I},
		{"control: always grateful", "Nurse", "We will always be grateful for you accepting our invitation to interview for the Nurse position. " + en, R},
		{"like to thank", "Nurse", "We would like to thank you for accepting our invitation to interview for the Nurse position. " + en, R},
		{"grateful that", "Nurse", "We are grateful that you accepted our invitation to interview for the Nurse position. " + en, R},
	})
}
