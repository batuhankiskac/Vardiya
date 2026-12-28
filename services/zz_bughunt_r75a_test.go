package services

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const r75aNo = "Unfortunately, we will not be moving forward with your application for the "

// Round 75, reviewer A. "davet edildiniz" and "davet edilmiş bulunmaktasınız" are how a
// Turkish mail invites now. reRecalled takes them for the past, and beside the refusal of a
// position with a similar title the invitation is lost.
func TestR75ATurkishInvitationOfNow(t *testing.T) {
	const no = "Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı. "
	r73aMails(t, r74aMail{
		{"davet edildiniz", "Hemşire", no + "Hemşire pozisyonu için mülakata davet edildiniz.", model.StateInterview},
		{"davet edilmiş bulunmaktasınız", "Hemşire", no + "Hemşire pozisyonu için 12 Ocak'ta mülakata davet edilmiş bulunmaktasınız.", model.StateInterview},
		{"control: davet etmek istiyoruz", "Hemşire", no + "Sizi Hemşire pozisyonu için mülakata davet etmek istiyoruz.", model.StateInterview},
		{"control: another position", "Hemşire", "Maalesef Aşçı pozisyonu için başka bir adayla ilerlemeye karar verdik. Hemşire pozisyonu için mülakata davet edildiniz.", model.StateInterview},
		{"control: davet edilmiştiniz", "Hemşire", "Geçen hafta Hemşire pozisyonu için mülakata davet edilmiştiniz. Maalesef Servis Hemşiresi pozisyonu için başka bir adayla ilerlemeye karar verdik.", model.StateRejected},
		{"control: davet etmiştik", "Hemşire", "Geçen hafta sizi Hemşire pozisyonu için mülakata davet etmiştik. Maalesef Servis Hemşiresi pozisyonu için başka bir adayla ilerlemeye karar verdik.", model.StateRejected},
	})
}

// An invitation of last week in other words than reRecalled knows: the refusal that names
// the job by a longer title becomes an interview (R74A-1 is half fixed).
func TestR75ARefusalAfterAnInvitationOfThePast(t *testing.T) {
	r73aMails(t, r74aMail{
		{"had the pleasure of inviting", "Nurse", "Last week we had the pleasure of inviting you to an interview for the Nurse position. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"have been invited last week", "Nurse", "You have been invited to an interview for the Nurse position last week. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"after our invitation", "Nurse", "After our invitation to an interview for the Nurse position last week, we met many people. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"control: we invited you", "Nurse", "Last week we invited you to an interview for the Nurse position. " + r75aNo + "Registered Nurse position.", model.StateRejected},
		{"control: invited now", "Nurse", r75aNo + "Head Nurse position. However, we would like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: have been invited, now", "Nurse", r75aNo + "Head Nurse position. You have been invited to an interview for the Nurse position.", model.StateInterview},
	})
}
