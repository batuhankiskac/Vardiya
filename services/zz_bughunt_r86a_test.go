package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR86AMails(t *testing.T) {
	const tr = " Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı."
	const en = r75aNo + "Head Nurse position. "
	const d = "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz "
	R, I := model.StateRejected, model.StateInterview
	_ = en
	r73aMails(t, r74aMail{
		{"control zaman ayırdığınız için", "Hemşire", d + "ve zaman ayırdığınız için teşekkür ederiz." + tr, R},
		{"zamana teşekkür", "Hemşire", d + "ve bizimle görüşmek için ayırdığınız zamana teşekkür ederiz." + tr, R},
		{"zaman nedeniyle", "Hemşire", d + "ve bizimle görüşmek için zaman ayırdığınızdan dolayı teşekkür ederiz." + tr, R},
		{"zaman ayırmanız için", "Hemşire", d + "ve bizimle görüşmek için zaman ayırmanız için teşekkür ederiz." + tr, R},
		{"görüşmek üzere geldiğiniz için", "Hemşire", d + "ve bizimle görüşmek üzere geldiğiniz için teşekkür ederiz." + tr, R},
		{"zahmet", "Hemşire", d + "ve görüşmek için hastanemize kadar geldiniz, teşekkür ederiz." + tr, R},
		{"yapılacaktı", "Hemşire", d + "için teşekkür ederiz, görüşmeniz 5 Ocak'ta yapılacaktı." + tr, R},
		{"görüşmemiz bizim için faydalı", "Hemşire", "Geçen hafta Hemşire pozisyonu için yaptığımız görüşmemiz için teşekkür ederiz, sizinle çalışmak bizim için mutluluk olacaktı." + tr, R},
		{"görüşme sonrası değerlendirme olacak", "Hemşire", "Geçen hafta Hemşire pozisyonu için yaptığımız mülakat görüşmemizin sonucu en geç cuma günü belli olacak." + tr, R},
		{"görüşmemiz sonucu cuma belli olacak", "Hemşire", "Hemşire pozisyonu için geçen hafta yaptığımız mülakat görüşmemiz hakkında kararımız cuma günü belli olacaktır." + tr, R},
		{"görüşmeniz sonrası bilgilendirme yapılacak", "Hemşire", "Hemşire pozisyonu için geçen hafta yaptığımız mülakat görüşmeniz hakkında cuma günü bilgilendirme yapılacaktır." + tr, R},
		{"control bilgilendireceğiz", "Hemşire", "Hemşire pozisyonu için geçen hafta yaptığımız mülakat görüşmeniz hakkında cuma günü sizi bilgilendireceğiz." + tr, R},
		{"değerlendirmesi yapılacak", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz için teşekkür ederiz, görüşmeniz hakkında değerlendirme cuma günü yapılacaktır." + tr, R},
		{"davet kabul, görüşmesi için adres", "Hemşire", "Davetimizi kabul ettiğiniz Hemşire pozisyonu mülakatı için adresimiz Atatürk Cad. 5." + tr, I},
		{"virgüllü istek", "Hemşire", d[:len(d)-1] + ", uygun saati seçmek için bağlantıya tıklayınız." + tr, I},
		{"şimdiden", "Hemşire", d + "ve saatinde geleceğiniz için şimdiden teşekkür ederiz." + tr, I},
		{"yapılmayacak", "Hemşire", "Hemşire pozisyonu için davet ettiğimiz mülakat görüşmeniz bu hafta yapılamayacaktır." + tr, R},
		{"yapılacaktı, ertelendi", "Hemşire", d + "için teşekkür ederiz, görüşmeniz 5 Ocak'ta yapılacaktı ancak alımı durdurduk." + tr, R},
		{"control alımı durdurduk", "Hemşire", d + "için teşekkür ederiz ancak alımı durdurduk." + tr, R},
		{"control yapılacaktır", "Hemşire", d + "için teşekkür ederiz, görüşmeniz 5 Ocak'ta yapılacaktır." + tr, I},
		{"yapılmayacaktır", "Hemşire", d + "için teşekkür ederiz, görüşmeniz iki aday için yapılmayacaktır." + tr, R},
		{"değerlendirme olumlu olacaktı", "Hemşire", d + "için teşekkür ederiz, görüşmeniz sonrasında size e-posta ile bilgilendirme yapılacaktır." + tr, R},
		{"en will forever", "Nurse", "We will always very much appreciate you accepting our invitation to interview for the Nurse position. " + en, R},
	})
}
