package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 78, reviewer A. The usual thanks of a refusal after an interview ("for accepting our
// invitation", "davetimizi kabul ettiğiniz için") hold no word reLooksBack knows, so the
// refused application is stored as an interview. Rejected at 4b6177f.
func TestR78AThanksForAcceptingTheInvitation(t *testing.T) {
	const (
		en = r75aNo + "Registered Nurse position."
		tr = "Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı."
		ok = r75aNo + "Head Nurse position. "
	)
	r73aMails(t, r74aMail{
		{"accepting our invitation", "Nurse", "Thank you for accepting our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"you accepted our invitation", "Nurse", "We were delighted that you accepted our invitation to interview for the Nurse position. " + en, model.StateRejected},
		{"davetimizi kabul ettiğiniz için", "Hemşire", "Hemşire pozisyonu için mülakat davetimizi kabul ettiğiniz için teşekkür ederiz. " + tr, model.StateRejected},
		{"davetimize olumlu yanıt verdiğiniz için", "Hemşire", "Hemşire pozisyonu için mülakat davetimize olumlu yanıt verdiğiniz için teşekkür ederiz. " + tr, model.StateRejected},
		{"davet edilen adaylardan biriydiniz", "Hemşire", "Hemşire pozisyonu için mülakata davet edilen adaylardan biriydiniz. " + tr, model.StateRejected},
		// controls
		{"control: thank you for attending", "Nurse", "Thank you for attending the interview for the Nurse position. " + en, model.StateRejected},
		{"control: we invited you", "Nurse", "We invited you to an interview for the Nurse position. " + en, model.StateRejected},
		{"control: davet etmiştik", "Hemşire", "Hemşire pozisyonu için sizi mülakata davet etmiştik. " + tr, model.StateRejected},
		{"control: would like to invite", "Nurse", ok + "We would like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: please select a time", "Nurse", ok + "Please select a time for your interview for the Nurse position.", model.StateInterview},
		{"control: davet ediyoruz", "Hemşire", tr + " Hemşire pozisyonu için sizi mülakata davet ediyoruz.", model.StateInterview},
		{"control: davet edilmenize karar verilmiştir", "Hemşire", tr + " Hemşire pozisyonu için mülakata davet edilmenize karar verilmiştir.", model.StateInterview},
	})
}
