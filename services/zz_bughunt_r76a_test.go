package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const r76aNo = "Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı. "

// Round 76, reviewer A. invitesToday knows too few ways to invite: beside the refusal of a
// position with a similar title these invitations of today are stored as a rejection.
// All of them were an interview at 544c10d.
func TestR76AInvitationOfTodayInOtherWords(t *testing.T) {
	const en = r75aNo + "Head Nurse position. "
	r73aMails(t, r74aMail{
		{"We are inviting you", "Nurse", en + "We are inviting you to an interview for the Nurse position.", model.StateInterview},
		{"We would like to arrange", "Nurse", en + "We would like to arrange an interview with you for the Nurse position.", model.StateInterview},
		{"We would like to set up", "Nurse", en + "We would like to set up an interview with you for the Nurse position.", model.StateInterview},
		{"We would like to move forward", "Nurse", en + "We would like to move forward with an interview for the Nurse position.", model.StateInterview},
		{"davetlisiniz", "Hemşire", r76aNo + "Hemşire pozisyonu için mülakata davetlisiniz.", model.StateInterview},
		{"mülakata bekliyoruz", "Hemşire", r76aNo + "Hemşire pozisyonu için sizi mülakata bekliyoruz.", model.StateInterview},
		{"mülakat yapmak istiyoruz", "Hemşire", r76aNo + "Hemşire pozisyonu için sizinle mülakat yapmak istiyoruz.", model.StateInterview},
		{"görüşme planlamak istiyoruz", "Hemşire", r76aNo + "Hemşire pozisyonu için sizinle bir görüşme planlamak istiyoruz.", model.StateInterview},
		// controls
		{"control: would like to invite", "Nurse", en + "We would like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: davet ediyoruz", "Hemşire", r76aNo + "Hemşire pozisyonu için sizi mülakata davet ediyoruz.", model.StateInterview},
		{"control: last week we invited you", "Nurse", "Last week we invited you to an interview for the Nurse position. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"control: davet etmiştik", "Hemşire", "Geçen hafta sizi Hemşire pozisyonu için mülakata davet etmiştik. " + r76aNo, model.StateRejected},
	})
}

// A plain invitation that also names an earlier talk ("last week", "previous", "geçen") is
// taken for one of the past. An interview at 544c10d.
func TestR76AInvitationThatNamesAnEarlierTalk(t *testing.T) {
	const en = r75aNo + "Head Nurse position. "
	r73aMails(t, r74aMail{
		{"after the call last week", "Nurse", en + "Following your phone call last week, we would like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"our previous conversation", "Nurse", en + "Based on our previous conversation, we are pleased to invite you to an on-site interview for the Nurse position.", model.StateInterview},
		{"geçen haftaki görüşme", "Hemşire", r76aNo + "Geçen hafta yaptığımız telefon görüşmesinin ardından sizi Hemşire pozisyonu için yüz yüze mülakata davet ediyoruz.", model.StateInterview},
		// controls
		{"control: no earlier talk", "Nurse", en + "We are pleased to invite you to an on-site interview for the Nurse position.", model.StateInterview},
		{"control: have been invited last week", "Nurse", "You have been invited to an interview for the Nurse position last week. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"control: had the pleasure last week", "Nurse", "Last week we had the pleasure of inviting you to an interview for the Nurse position. " + r75aNo + "Registered Nurse position.", model.StateRejected},
	})
}

// "You had been invited" is of the past; reInvitesNow reads its "been invited" as now.
func TestR76ARefusalAfterHadBeenInvited(t *testing.T) {
	r73aMails(t, r74aMail{
		{"had been invited", "Nurse", "You had been invited to an interview for the Nurse position. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"were invited, please", "Nurse", "You were invited to an interview for the Nurse position, so please let us know if you would like feedback. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"davet etmek istemiştik", "Hemşire", "Sizi Hemşire pozisyonu için mülakata davet etmek istemiştik. " + r76aNo, model.StateRejected},
		{"control: were invited", "Nurse", "You were invited to an interview for the Nurse position. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"control: have been invited", "Nurse", r75aNo + "Head Nurse position. You have been invited to an interview for the Nurse position.", model.StateInterview},
	})
}
