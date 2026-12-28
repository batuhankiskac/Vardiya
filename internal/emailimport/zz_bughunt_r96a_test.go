package emailimport

import "testing"

const r96No = "Thank you for coming to see us. Unfortunately your interview was unsuccessful. "

// A weak refusal beside a sentence that only mentions a job offer or a later interview.
func TestR96AWeakRefusalIsNoOfferOrInvitation(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", r96No + "We have offered the position to another candidate."},
		{"rejected", r96No + "If another role comes up we will invite you for an interview."},
		{"rejected", r96No + "We would be happy to offer you feedback by phone."},
		{"rejected", "Unfortunately you were unsuccessful. We could only offer the position to one candidate."},
		{"offer", "Your interview in May was unsuccessful. However, a place has become free and we can now offer you the position of Staff Nurse."},
		{"interview", "You came to an interview in May but were unsuccessful. You are invited to an interview on Monday 5 January at 10:00."},

		{"rejected", r96No + "We could only offer the position to one candidate."},
		{"rejected", r96No + "We interview many people for each role and can only offer the position to one."},
		{"rejected", r96No + "All job offers have now been sent."},
		{"rejected", "You interviewed well but were unsuccessful. We could only offer the position to one candidate."},
		{"rejected", r96No + "We may invite you to an interview for other roles later."},
		{"rejected", "You interviewed well but were unsuccessful. We may invite you to an interview for other roles later."},
		{"rejected", r96No + "Only candidates with a licence are invited to an interview."},
	})
}

// "You were unsuccessful" behind "your previous application" is the earlier application.
func TestR96APreviousApplicationYouWere(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"none", "Your previous application was unsuccessful. A similar role is open now on our website."},
		{"interview", "Following your previous application you were unsuccessful. We would like to invite you to an interview on Monday 5 January at 10:00."},
		{"rejected", "Your first application was strong, but you have been unsuccessful on this occasion."},

		{"none", "Following your previous application you were unsuccessful. A similar role is open now on our website."},
		{"none", "Your previous application was considered in May and you were unsuccessful. A similar role is open now on our website."},
		{"none", "After your last application for Staff Nurse you were unsuccessful. The role is open again, please apply on our website."},
		{"interview", "Following your previous application you were unsuccessful. You are invited to an interview on Monday 5 January at 10:00."},
		// Wrong at b3bd157 as well: the invitation in the sentence of the weak refusal.
		{"interview", "Your interview in May was unsuccessful, but you are invited to an interview for the Ward Nurse role on Monday 5 January at 10:00."},
	})
}

// A failed booking stays a booking when its day or its job follows.
func TestR96AFailedBookingWithADay(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"none", "Your interview booking was unsuccessful. Please pick a new time."},
		{"none", "Your interview video upload was not successful. Please send it again."},
		{"rejected", "Unfortunately, your interview on Monday was unsuccessful."},
		{"rejected", "Unfortunately, your interview for the Booking Clerk role was unsuccessful."},

		{"none", "Your interview booking for Monday at 10:00 was unsuccessful. Please pick a new time."},
		{"none", "Your interview booking on Monday 5 January was not successful. Please pick a new time."},
		{"none", "Your interview reservation with Jane Miller was unsuccessful."},
		{"none", "Your interview video upload from Monday was not successful. Please send it again."},
		{"none", "Your interview connection test was unsuccessful. Please check your camera."},
		{"none", "Your interview travel claim was unsuccessful. Please send the receipts."},
		// Missed at b3bd157 as well: the job is called so.
		{"rejected", "Unfortunately, your interview for the post of Head of Delivery was unsuccessful."},
	})
}

// Refusals that were read until b3bd157.
func TestR96ARefusalsNoLongerRead(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		// Controls: right today.
		{"rejected", "You applied for the Staff Nurse role and were unsuccessful."},
		{"rejected", "Your candidacy was unsuccessful."},
		{"none", "You applied for a role with us some time ago and were unsuccessful. We have a new vacancy that may suit you. Apply on our website."},
		{"none", "You made a booking but were unsuccessful. Please choose another slot."},
		{"none", "You attended the online test but were unsuccessful in opening it. Please try the link again."},

		{"rejected", "You applied for the Staff Nurse role two weeks ago and were unsuccessful."},
		{"rejected", "You applied before the closing date but were unsuccessful."},
		{"rejected", "You made a good impression but were unsuccessful."},
		{"rejected", "You made a strong application but were unsuccessful."},
		{"rejected", "You did well in the interview but were unsuccessful in obtaining the post."},
		{"rejected", "You did well in the test but were unsuccessful in securing a place."},
		{"rejected", "Unfortunately your candidacy as Staff Nurse was unsuccessful."},
		{"rejected", "Unfortunately your candidature to the post was not successful."},
		{"rejected", "Unfortunately your profile and cover letter were not successful."},
	})
	m := Message{Subject: "Hemşire başvurusu", From: "ik@betaklinik.com", Text: "Merhaba Ayşe,\n\nYoğunluk nedeniyle size zamanında dönemediğimiz başvurunuz olumsuz sonuçlanmıştır.\n\nSaygılarımızla\nBeta Klinik"}
	if r, _ := ClassifyResponse(m); r.Kind != ResponseRejected {
		t.Errorf("%q: %s", r.Kind, m.Text)
	}
}
