package emailimport

import "testing"

func TestR96WeakRefusalNeighbours(t *testing.T) {
	r92aRun(t, []struct{ want, text string }{
		{"interview", "You came to an interview in January but were unsuccessful. You are invited to an interview on Monday 5 May at 10:00."},
		{"interview", "Your interview in May was unsuccessful. You are invited to an interview for another role later this week."},
		{"interview", "Your interview in May was unsuccessful. However, we invite you to an interview for another role on Monday 5 January at 10:00."},
		{"offer", "You interviewed well but were unsuccessful for the senior post. We can offer you the position of Staff Nurse."},
		{"rejected", r96No + "The position has been offered to another candidate."},
		{"rejected", r96No + "We only invite candidates with a licence to an interview."},
		{"rejected", r96No + "We had many applicants and could offer the job to one person only."},
		{"rejected", r96No + "Thank you again for attending the interview and good luck."},
		{"rejected", "You applied three weeks ago but were unsuccessful."},
		{"rejected", "You applied for the post in Leeds but were unsuccessful in gaining a place."},
		{"none", "You applied to us two years ago and were unsuccessful. The role is open again, please apply on our website."},
		{"none", "Your assessment link was unsuccessful. Please send it again."},
		{"rejected", "Unfortunately your technical assessment was unsuccessful."},
		{"rejected", "Unfortunately your interview with the camera team was unsuccessful."},
		{"rejected", "Unfortunately, your interview was unsuccessful, but we would like to keep your CV."},
		{"rejected", "Unfortunately, your interview was unsuccessful, but we thank you for attending the interview."},
	})
	for _, text := range []string{"Başvurunuzu aldık. 30 gün içinde dönüş yapmadığımız başvurular olumsuz sonuçlanmıştır.", "Başvurunuz bize ulaştı. Dönüş yapılmayan adayların başvurusu olumsuz sonuçlanmıştır."} {
		if r, _ := ClassifyResponse(Message{Subject: "Başvurunuz", From: "ik@betaklinik.com", Text: "Merhaba Ayşe,\n\n" + text}); r.Kind == ResponseRejected {
			t.Errorf("%s: %s", text, r.Kind)
		}
	}
}
