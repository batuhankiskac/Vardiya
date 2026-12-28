package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR84AMails(t *testing.T) {
	const tr = " Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı."
	const en = r75aNo + "Head Nurse position. "
	H := "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve "
	r73aMails(t, r74aMail{
		{"T control tesekkur", "Hemşire", H + "zaman ayırdığınız için teşekkür ederiz." + tr, model.StateRejected},
		{"T mutesekkiriz", "Hemşire", H + "zaman ayırdığınız için müteşekkiriz." + tr, model.StateRejected},
		{"T sirket adina size cok", "Hemşire", H + "zaman ayırdığınız için şirketimiz adına size çok teşekkür ederiz." + tr, model.StateRejected},
		{"T hastanemiz ve ekibimiz adina", "Hemşire", H + "görüşmeye katıldığınız için hastanemiz ve tüm ekibimiz adına teşekkür ederiz." + tr, model.StateRejected},
		{"T ayirdiginiz icin hastanemiz ve ekibimiz adina", "Hemşire", H + "bize zaman ayırdığınız için hastanemiz ve tüm ekibimiz adına teşekkür ederiz." + tr, model.StateRejected},
		{"T mutluyuz", "Hemşire", H + "bizimle tanıştığınız için mutluyuz." + tr, model.StateRejected},
		{"T mutlu olduk", "Hemşire", H + "bize zaman ayırdığınız için çok mutlu olduk." + tr, model.StateRejected},
		{"T sukran", "Hemşire", H + "bize zaman ayırdığınız için şükranlarımızı sunarız." + tr, model.StateRejected},
		{"T sagolun", "Hemşire", H + "bize zaman ayırdığınız için sağ olun." + tr, model.StateRejected},
		{"T gosterdiginiz ilgi icin", "Hemşire", H + "gösterdiğiniz ilgi için teşekkürlerimizi sunarız." + tr, model.StateRejected},
		{"I bildirmeniz icin simdiden tesekkur", "Hemşire", H + "uygun saati bildirmeniz için şimdiden teşekkür ederiz." + tr, model.StateInterview},
		{"I bildirmeniz control", "Hemşire", H + "uygun saati bildirmeniz için bağlantıya tıklayın." + tr, model.StateInterview},
		{"I etmeniz simdiden", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul etmeniz için şimdiden teşekkür ederiz." + tr, model.StateInterview},
		{"I if you accepted", "Nurse", en + "We would be grateful if you accepted our invitation to an interview for the Nurse position.", model.StateInterview},
		{"I would appreciate it if you accepted", "Nurse", en + "We would appreciate it if you accepted our invitation to an interview for the Nurse position.", model.StateInterview},
		{"I grateful for your reply", "Nurse", en + "You are invited to an interview for the Nurse position and we would be grateful for your reply.", model.StateInterview},
		{"I must be thankful", "Nurse", en + "We would be thankful for you accepting our invitation to an interview for the Nurse position.", model.StateInterview},
		{"T grateful for you accepting", "Nurse", "We are grateful for you accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"T would like to be grateful", "Nurse", "We would like to thank you for accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"T should say grateful for", "Nurse", "I should say we remain grateful for you accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"T will always be grateful for", "Nurse", "We will always be grateful for you accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"T will appreciate", "Nurse", "We will always appreciate you accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
	})
}
