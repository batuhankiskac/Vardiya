package emailimport

import "testing"

// A refusal said of something near the application counts, unless the mail invites,
// offers or asks to try again.
func TestR95WeakRefusal(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		{"rejected", "Thank you for coming to the interview last Monday. Unfortunately, your interview was unsuccessful."},
		{"rejected", "Thank you for attending an interview with us. We enjoyed meeting you. Unfortunately your interview was not successful on this occasion. We wish you all the best."},
		{"rejected", "Thank you for your application. Unfortunately, it was not successful. Please do try again in the future."},
		{"rejected", "Thank you for your application. Unfortunately, it was not successful. We hope you will apply for other roles with us."},
		{"rejected", "You interviewed very well but were unsuccessful. If you would like feedback, please call us."},
		{"rejected", "Unfortunately your interview was unsuccessful. Please check our website for new vacancies."},
		{"rejected", "You applied for the Staff Nurse role last year and were unsuccessful this time."},
		{"interview", "You came to an interview in May but were unsuccessful. We would be delighted to see you again: please join us for an interview on Monday 5 January at 10:00."},
		{"interview", "Your interview in May was unsuccessful, but we would like to invite you to an interview for another role on Monday 5 January at 10:00."},
		{"none", "Your interview was unsuccessful due to a system error. Please choose another slot."},
		{"received", "We have received your application. If you receive no communication within 3 weeks, your application was not successful."},
		{"received", "We have received your application. If you are not called for interview by 5 May, you have been unsuccessful."},
		{"received", "Başvurunuzu aldık. 30 gün içinde sizi aramazsak başvurunuz olumsuz sonuçlanmıştır."},
		{"received", "Başvurunuzu aldık. 30 gün içinde dönüş yapılmamışsa başvurunuz olumsuz sonuçlanmış demektir."},
		{"rejected", "Size uygun bir pozisyon olmazsa bile özgeçmişinizi saklayacağız, başvurunuz olumsuz sonuçlanmıştır."},
		{"rejected", "Your first application was strong, but you have been unsuccessful on this occasion."},
	})
	// The subject alone invites to nothing.
	for _, c := range []struct{ subject, want string }{{"Your interview", "rejected"}, {"Interview invitation", "rejected"}, {"Re: Interview", "rejected"}} {
		r, _ := ClassifyResponse(Message{Subject: c.subject, Text: "Dear Ayse,\n\nThank you for coming in. Unfortunately, your interview was unsuccessful.\n\nKind regards\nBeta Clinic", From: "hr@betaclinic.com"})
		if string(r.Kind) != c.want {
			t.Errorf("%s: %s, want %s", c.subject, r.Kind, c.want)
		}
	}
}
