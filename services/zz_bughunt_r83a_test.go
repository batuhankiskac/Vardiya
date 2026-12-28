package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR83AMails(t *testing.T) {
	const tr = " Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı."
	const en = r75aNo + "Head Nurse position. "
	H := "Hemşire pozisyonu için "
	r73aMails(t, r74aMail{
		{"T zaman ayırmanız için", "Hemşire", H + "mülakat davetimizi kabul ettiğiniz ve zaman ayırmanız için teşekkür ederiz." + tr, model.StateRejected},
		{"T katılımınız için", "Hemşire", H + "mülakat davetimizi kabul ettiğiniz ve katılımınız için teşekkür ederiz." + tr, model.StateRejected},
		{"T dün görüşmeniz", "Hemşire", "Dün Hemşire pozisyonu için yaptığınız mülakat görüşmeniz için teşekkür ederiz." + tr, model.StateRejected},
		{"I seçmek için", "Hemşire", H + "mülakat davetimizi kabul ettiğiniz ve uygun olduğunuz saati seçmek için aşağıdaki bağlantıyı kullanın." + tr, model.StateInterview},
		{"I takdirde görüşme için", "Hemşire", H + "mülakat davetimizi kabul ettiğiniz ve uygun olduğunuz takdirde görüşme için bir saat seçin." + tr, model.StateInterview},
		{"I bildirmek için", "Hemşire", H + "mülakat davetimizi kabul ettiğinizi ve uygun saati bildirmek için bağlantıya tıklayın." + tr, model.StateInterview},
		{"I kabul etmeniz için", "Hemşire", H + "mülakat davetimizi kabul etmeniz için cuma gününe kadar vaktiniz var." + tr, model.StateInterview},
		{"I bildirmeniz için", "Hemşire", H + "mülakat davetimizi kabul ettiğiniz ve uygun saati bildirmeniz için size bir bağlantı gönderdik." + tr, model.StateInterview},
		{"I grateful", "Nurse", en + "We would be grateful for you accepting our invitation to an interview for the Nurse position by Friday.", model.StateInterview},
		{"I kindly", "Nurse", en + "We would kindly appreciate your accepting our invitation to an interview for the Nurse position by Friday.", model.StateInterview},
		{"I it would be appreciated", "Nurse", en + "You are invited to an interview for the Nurse position and your reply would be appreciated.", model.StateInterview},
		{"T would like to say", "Nurse", "We would like to say how much we appreciate you accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"T would like you to know we appreciate", "Nurse", "We would truly appreciate feedback on your interview for the Nurse position last week. " + en, model.StateRejected},
		{"T thank you for accepting", "Nurse", "Thank you for accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"T appreciate you taking the time", "Nurse", "We appreciate you taking the time to interview for the Nurse position. " + en, model.StateRejected},
	})
}
