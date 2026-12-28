package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// From R79A-3: the usual thanks for a past interview in other words, beside the refusal of a
// position with a similar title.
func TestR80AThanksForAccepting(t *testing.T) {
	const (
		en = r75aNo + "Head Nurse position. "
		tr = "Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı. "
	)
	r73aMails(t, r74aMail{
		{"kabul ettiğiniz ve zaman ayırdığınız için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz ve zaman ayırdığınız için teşekkür ederiz. " + tr, model.StateRejected},
		{"davetimize olumlu yanıt verdiğiniz ve", "Hemşire", "Hemşire pozisyonu için mülakat davetimize olumlu yanıt verdiğiniz ve bize vakit ayırdığınız için teşekkür ederiz. " + tr, model.StateRejected},
		{"kabul ettiğinizden", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğinizden dolayı teşekkür ederiz. " + tr, model.StateRejected},
		{"davet edilen adaylar arasından", "Hemşire", "Hemşire pozisyonu için mülakata davet edilen adaylar arasından bir seçim yaptık. " + tr, model.StateRejected},
		{"davet edilen adayların değerlendirmesi", "Hemşire", "Hemşire pozisyonu için mülakata davet edilen adayların değerlendirmesi tamamlandı. " + tr, model.StateRejected},
		{"we appreciate you accepting", "Nurse", "We appreciate you accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"thank you for kindly accepting", "Nurse", "Thank you for kindly accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"thank you for your time and for accepting", "Nurse", "Thank you for your time and for accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"control: for accepting", "Nurse", "Thank you for accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"control: kabul ettiğiniz için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz için teşekkür ederiz. " + tr, model.StateRejected},
		{"control: by accepting the invitation", "Nurse", en + "Please select a time for your interview for the Nurse position by accepting the calendar invitation.", model.StateInterview},
		{"control: kabul ettiğinizi bildirin", "Hemşire", tr + "Hemşire pozisyonu için mülakat davetimizi kabul ettiğinizi cuma gününe kadar bildirmenizi rica ederiz.", model.StateInterview},
		{"kabul ettiğiniz takdirde", "Hemşire", tr + "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz takdirde saatinizi seçmenizi rica ederiz.", model.StateInterview},
	})
}
