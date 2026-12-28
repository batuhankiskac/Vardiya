package emailimport

import "testing"

// Common wordings around "unsuccessful", which every round from 88 to 91 broke somewhere.
func TestR92UnsuccessfulInCommonWords(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		{"rejected", "Although you were unsuccessful on this occasion, we would like to keep your CV on file."},
		{"rejected", "Even though you were unsuccessful this time, we encourage you to apply again."},
		{"rejected", "I regret to inform you that you have been unsuccessful in your application for the Staff Nurse role."},
		{"rejected", "Unfortunately your application has been unsuccessful."},
		{"rejected", "Your application to the 2026 graduate programme has been unsuccessful."},
		{"rejected", "Unfortunately, your application for the Staff Nurse role starting in March 2026 was unsuccessful."},
		{"rejected", "Thank you for coming to the interview last week. After careful consideration, you were unsuccessful."},
		{"rejected", "As we discussed on the phone, your application was unsuccessful."},
		{"rejected", "Following our call, your application was unsuccessful."},
		{"rejected", "You were unsuccessful in securing a place on this occasion."},
		{"rejected", "There were many strong candidates and unfortunately you were unsuccessful in your interview."},
		{"rejected", "I'm sorry to tell you that you were unsuccessful, and I wanted to explain why."},
		{"rejected", "You have sadly been unsuccessful on this occasion."},
		{"rejected", "Your recent application has unfortunately been unsuccessful."},
		{"rejected", "Thank you for submitting your application, which has been unsuccessful."},
		{"rejected", "We have reviewed your application and regret that it has been unsuccessful."},
		{"rejected", "You applied for the Staff Nurse role and were unsuccessful on this occasion."},
		{"rejected", "Unfortunately, your interview was unsuccessful."},
		{"rejected", "Your interview was not successful this time."},
		{"rejected", "Application status: not successful."},
		{"rejected", "The outcome of your application is that you were not successful."},
		{"rejected", "You were ultimately not successful."},
		{"rejected", "Thank you for submitting your application. I'm sorry to say that it wasn't successful."},
		{"rejected", "We received many applications and yours was not successful."},
		{"rejected", "I'm afraid you were not successful on this occasion."},
		{"rejected", "I am sorry to say that you've not been successful."},
		{"rejected", "We have now reviewed your application and it has not been successful."},
		{"none", "The upload was not successful. Please send your application again."},
		{"none", "If your application isn't successful, we will tell you by email."},
		{"none", "We tried to call you about your application. Unfortunately, it was unsuccessful. Please call us."},
		{"none", "Your payment has been unsuccessful."},
		{"none", "We have not been successful in reaching you by phone. Please call us."},
		{"none", "Do not worry if you weren't successful last time, we are hiring again."},
		{"rejected", "We have carefully reviewed your application, but it was not successful on this occasion."},
		{"rejected", "Thank you for applying. After careful review of your application, it has not been successful."},
		{"rejected", "Thank you for coming to the assessment day. You performed well but were unsuccessful."},
		{"rejected", "You have been considered for the role but were not successful."},
		{"rejected", "Your application for the role of Booking Clerk was not successful."},
		{"rejected", "Your application to join the Contact Centre team was unsuccessful."},
		{"rejected", "Thank you for your interest. Your CV was not successful at the first stage."},
		{"none", "Your previous application was unsuccessful, but we have a new role that may suit you."},
		{"none", "Your interview confirmation was not successful. Please confirm again."},
		{"none", "We emailed you about your application but it was unsuccessful. Please check your address."},
		{"none", "Thank you for your application. The video call did not open and it was unsuccessful, please try again."},
		{"none", "If you are unsuccessful, we will let you know by email."},
		{"none", "Candidates who were unsuccessful can ask for feedback."},
		{"none", "Our attempts to contact you were unsuccessful. Please call us."},
		{"none", "Your login was unsuccessful. Please reset your password."},
		{"none", "The payment for your course was unsuccessful."},
		{"none", "We will explain to you why your application was unsuccessful if you ask us to."},
	})
}

// Receipts and answers in Turkish around "dönüş".
func TestR94TurkishAnswerWords(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		{"received", "Başvurunuz bize ulaştı. İki hafta içinde size ulaşmazsak başvurunuz olumsuz sonuçlanmıştır."},
		{"received", "Başvurunuzu aldık. Tarafımızdan dönüş yapılmayan adaylar olumsuz değerlendirilmiş sayılır."},
		{"rejected", "Size daha önce dönüş yapamadığımız için özür dileriz. Başvurunuz olumsuz sonuçlanmıştır."},
		{"rejected", "Başvurunuza geç dönüş yaptığımız için özür dileriz, maalesef başvurunuz olumsuz sonuçlanmıştır."},
		{"rejected", "Maalesef başvurunuz olumsuz sonuçlanmıştır. Bize dönüş yapmazsanız verileriniz silinecektir."},
	})
}
