package emailimport

import "testing"

const r95Inv = "We would like to invite you to an interview on Monday 5 January at 10:00."

// An earlier application, named before a new invitation or offer, is not the news.
func TestR95AEarlierApplicationBesideAnInvitation(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"interview", "You applied last year and were unsuccessful. " + r95Inv},
		{"interview", "You applied to us previously and were unsuccessful. " + r95Inv},
		{"interview", "Your previous application was unsuccessful, but we have a new role. " + r95Inv},
		{"rejected", "You applied for the Staff Nurse role and were unsuccessful on this occasion."},
		{"rejected", "You interviewed well but were not successful on this occasion."},
		{"rejected", "You were shortlisted for the role but have not been successful."},
		{"rejected", "Thank you for coming to the assessment day. You performed well but were unsuccessful."},

		// Right only because "would like to invite" outweighs the refusal that is read here.
		{"interview", "You applied to us before and were unsuccessful. " + r95Inv},

		{"interview", "You applied to us before and were unsuccessful. We would now like to invite you to an interview on Monday 5 January at 10:00."},
		{"interview", "You applied to us before and were unsuccessful. You are invited to an interview on Monday 5 January at 10:00."},
		{"interview", "You interviewed for the Ward Manager position in May but were unsuccessful. We are inviting you to an interview on Monday 5 January at 10:00."},
		{"interview", "You came to an interview with us in May but were unsuccessful. Are you available for an interview on Monday 5 January at 10:00?"},
		{"offer", "You interviewed for the Senior Nurse role but were unsuccessful. We are now able to offer you the position of Staff Nurse."},
		{"none", "You applied for a role with us some time ago and were unsuccessful. We have a new vacancy that may suit you. Apply on our website."},
	})
}

// What a system could not do with a CV, a profile or a booking is no refusal.
func TestR95ATechnicalFailureIsNoRefusal(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"none", "Your CV upload was not successful. Please try again."},
		{"none", "Your profile verification was unsuccessful. Please try again."},
		{"none", "You attempted to log in but were unsuccessful. Please try again."},
		{"rejected", "Thank you for your interest. Your CV was not successful at the first stage."},
		{"rejected", "Unfortunately your profile was not successful this time."},
		{"rejected", "You made it to the final round but were unsuccessful."},

		{"none", "Your profile update was not successful. Please try again."},
		{"none", "Your profile activation was unsuccessful. Please try again."},
		{"none", "Your resume import was unsuccessful. Please try again."},
		{"none", "Your CV conversion was unsuccessful. Please send a PDF."},
		{"none", "Your profile password reset was not successful. Please try again."},
		{"none", "You made a booking but were unsuccessful. Please choose another slot."},
		{"none", "You attended the online test but were unsuccessful in opening it. Please try the link again."},
	})
}

// Refusals that name the interview or the assessment in other common words.
func TestR95AInterviewRefusalsMissed(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "Unfortunately, your interview was unsuccessful."},
		{"rejected", "Unfortunately, your interview for the Staff Nurse role was unsuccessful."},
		{"none", "Your interview booking was unsuccessful. Please choose another slot."},
		{"none", "Your interview scheduling was unsuccessful. Please choose another time."},
		{"none", "Your interview recording was unsuccessful. Please record your answers again."},
		{"none", "Your interview reschedule was unsuccessful. Please pick another slot."},

		{"rejected", "Unfortunately your assessment centre was unsuccessful."},
		{"rejected", "Unfortunately your assessment day was not successful."},
		{"rejected", "Unfortunately your interview and presentation were unsuccessful."},
		{"rejected", "Unfortunately your interview, which took place on Monday, was unsuccessful."},
		{"rejected", "Unfortunately your interview (5 January) was unsuccessful."},
		{"rejected", "Unfortunately, your recent interview as a Staff Nurse was unsuccessful."},
		{"rejected", "Unfortunately your interview performance was unsuccessful."},
	})
}

// "I am emailing to let you know" is the letter itself, not a call in vain.
func TestR95AEmailingToLetYouKnow(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "I am writing to let you know that we have reviewed your application but it was unsuccessful."},
		{"none", "We emailed you about your application but it was unsuccessful. Please check your address."},
		{"interview", r94Inv + "I tried to call you but it was unsuccessful."},
		{"none", "I am writing about your application. I tried to call you but it was unsuccessful. Please ring me back."},

		{"rejected", "I am emailing to let you know that we have reviewed your application but it was unsuccessful."},
		{"rejected", "I am contacting you to let you know that we have reviewed your application and it has not been successful."},
		{"rejected", "We are emailing you to say that we have considered your application and it was not successful."},
	})
}

// The job can be in "Delivery" or "Registration": the application was refused, not a delivery.
func TestR95AJobNamedLikeABooking(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "Your application for the role of Booking Clerk was not successful."},
		{"rejected", "Your application for the role of Delivery Driver was unsuccessful."},
		{"none", "Your application payment was unsuccessful. Please try again."},
		{"none", "Your application upload was not successful. Please try again."},
		{"none", "Your interview check-in was unsuccessful. Please try again."},

		{"rejected", "Your application for the position of Head of Delivery was not successful."},
		{"rejected", "Your application for Head of Service Delivery was unsuccessful on this occasion."},
		{"rejected", "Your application for Production Scheduling was unsuccessful."},
		{"rejected", "Your application to work in Registration was unsuccessful."},
	})
}
