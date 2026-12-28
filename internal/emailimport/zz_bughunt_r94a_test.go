package emailimport

import "testing"

const r94Inv = "We were impressed by your application and would like to invite you to an interview on Monday 5 January at 10:00. "

// A call in vain, told as "but it was unsuccessful" behind a sentence about the application, is no refusal.
func TestR94ACallInVainBesideTheApplication(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"interview", r94Inv},
		{"interview", r94Inv + "I tried to call you but was unsuccessful."},
		{"interview", r94Inv + "I tried to call you but there was no answer."},
		{"rejected", "Thank you for submitting your application. I'm sorry to say that it wasn't successful."},
		{"rejected", "Thank you for your application. Unfortunately, it was unsuccessful on this occasion."},
		{"none", "We tried to call you about your application. Unfortunately, it was unsuccessful. Please call us."},

		{"interview", r94Inv + "I tried to call you but it was unsuccessful."},
		{"interview", "We have reviewed your application and would like to invite you to an interview on Monday 5 January at 10:00. I rang you this morning but it was unsuccessful."},
		{"offer", "We were delighted with your application and are pleased to offer you the position of Staff Nurse. I tried to call you but it was unsuccessful."},
		{"none", "I am writing about your application. I tried to call you but it was unsuccessful. Please ring me back."},
	})
}

// "not successful" was a refusal in all of these.
func TestR94ANotSuccessfulMissed(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "Your application was not successful."},
		{"rejected", "Your recent application has not been successful."},
		{"rejected", "Unfortunately, you were not successful on this occasion."},
		{"none", "Your payment was not successful."},
		{"none", "The upload was not successful. Please send your application again."},
		{"none", "We have not been successful in reaching you by phone. Please call us."},
		{"none", "I have called you a few times but have not been successful."},

		{"rejected", "Your recent application was not successful."},
		{"rejected", "Unfortunately your job application was not successful."},
		{"rejected", "Unfortunately, your online application was not successful on this occasion."},
		{"rejected", "Your applications were not successful."},
		{"rejected", "Thank you for your recent application. Unfortunately, it was not successful on this occasion."},
		{"rejected", "Thank you for your application. We have considered it carefully but unfortunately it was not successful."},
		{"rejected", "You interviewed well but were not successful on this occasion."},
		{"rejected", "You were shortlisted for the role but have not been successful."},
		{"rejected", "We are sorry to inform you that you have not been successful in reaching the shortlist."},
		{"rejected", "Unfortunately your profile was not successful this time."},
	})
}

// What went wrong with a booking or a login for the interview is not the interview.
func TestR94AInterviewBookingInVain(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "Unfortunately, your interview was unsuccessful."},
		{"rejected", "Unfortunately, your interview for the Staff Nurse role was unsuccessful."},
		{"none", "Your login was unsuccessful. Please reset your password."},
		{"none", "Your interview login was unsuccessful. Please try again."},

		{"none", "Your interview booking was unsuccessful. Please choose another slot."},
		{"none", "Your interview scheduling was unsuccessful. Please choose another time."},
		{"none", "Your interview check-in was unsuccessful. Please try again."},
		{"none", "As a result of a system error your registration was unsuccessful. Please register again."},
	})
}

// The general terms in an acknowledgement: nothing is decided yet.
func TestR94AGeneralTermsNotInvited(t *testing.T) {
	const got = "We have received your application. "
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"received", got + "If you have not been contacted within four weeks, you have been unsuccessful."},
		{"received", got + "If you do not hear from us within four weeks, you have not been successful."},
		{"rejected", "If you have not seen our letter yet: your application has been unsuccessful."},

		{"received", got + "If you have not been invited to interview within four weeks, your application has not been successful."},
		{"received", got + "If you have not been shortlisted within four weeks, you have been unsuccessful."},
		{"received", got + "If we do not contact you within four weeks, you have not been successful on this occasion."},
		{"received", got + "If you do not get a reply by 5 May, you have not been successful."},
	})
}

// The same in Turkish: "dönüş yapılmazsa ... olumsuz sonuçlanmış demektir" is in many receipts.
func TestR94AGeneralTermsTurkish(t *testing.T) {
	const got = "Başvurunuzu aldık. 30 gün içinde "
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"received", got + "tarafınıza dönüş yapılmaması durumunda başvurunuz olumsuz sonuçlanmış demektir."},
		{"received", got + "dönüş almazsanız başvurunuz olumsuz değerlendirilmiştir."},
		{"rejected", "Başvurunuz olumsuz sonuçlanmıştır."},
		{"rejected", "Başvurunuzu aldık. Maalesef başvurunuz olumsuz sonuçlanmıştır."},

		{"received", got + "dönüş yapılmazsa başvurunuz olumsuz sonuçlanmış demektir."},
		{"received", got + "dönüş yapmazsak başvurunuz olumsuz sonuçlanmıştır."},
		{"received", got + "sizinle iletişime geçilmezse başvurunuz olumsuz değerlendirilmiş demektir."},
		{"received", got + "geri dönüş yapılmayan başvurular olumsuz değerlendirilmiştir."},
	})
}
