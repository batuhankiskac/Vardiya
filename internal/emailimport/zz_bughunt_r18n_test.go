package emailimport

import "testing"

// Neighbours of the wording rules changed in round 18: one wrong word in a rule
// must not turn a mail into the opposite outcome.
func TestBughuntR18NNeighbours(t *testing.T) {
	const s = "Your application at Acme"
	r18aCheck(t, ResponseRejected,
		[2]string{s, "We decided to offer the position to another candidate."},
		[2]string{s, "Unfortunately we will offer the internship to a different applicant."},
		[2]string{s, "Teklifimizi başka bir adaya yaptık, ilginiz için teşekkür ederiz."},
		[2]string{s, "Her başvuruyu titizlikle inceledik ancak maalesef sizinle ilerleyemiyoruz."},
		[2]string{s, "Tüm adayları değerlendirdik, maalesef size olumlu dönüş yapamıyoruz."},
	)
	r18aCheck(t, ResponseOffer,
		[2]string{s, "We are pleased to offer you the position. If you do not sign by Friday, we will offer the role to another candidate."},
		[2]string{s, "We are pleased to offer you the position. After Friday we will offer it to another candidate."},
	)
	r18aCheck(t, "",
		[2]string{s, "Please send the documents. Otherwise we may offer the role to another candidate."},
		[2]string{s, "After 15 January we will offer the slot to another candidate."},
	)
}

// General notes about the process beside an acknowledgement or an invitation.
func TestBughuntR18NProcessNotes(t *testing.T) {
	const s = "Application received"
	r18aCheck(t, ResponseReceived,
		[2]string{s, "We have received your application. Candidates who are not selected will be informed by email."},
		[2]string{s, "We have received your application. If you were rejected for another role before, that does not affect this application."},
		[2]string{s, "Thank you for applying to Acme. We will review your application and we may contact you to schedule an interview."},
		[2]string{s, "Thank you for applying to Acme. If we would like to move forward, we'll invite you to an interview."},
		[2]string{s, "Thank you for applying to Acme. Selected candidates will be invited to an interview in February."},
		[2]string{s, "We received your application. We are unable to invite every applicant to an interview, but we will contact you either way."},
		[2]string{s, "Başvurunuz için teşekkür ederiz. Başvurunuzun olumsuz sonuçlanması durumunda da size bilgi vereceğiz."},
	)
	r18aCheck(t, ResponseInterview,
		[2]string{"Interview", "We would like to invite you to an interview. We cannot guarantee you a job offer at this stage."},
		[2]string{"Interview", "Unfortunately we are not able to offer remote interviews, so we would like to invite you to an interview at our Istanbul office."},
	)
	r18aCheck(t, ResponseRejected,
		[2]string{"Başvurunuz", "Pozisyon için teklif sürecini başka bir adayla tamamladık. Bizimle görüştüğünüz için teşekkür ederiz."},
		[2]string{"Your application", "Thank you for applying. Unfortunately, we can only offer interviews to a small number of qualified candidates and will not be taking your application forward."},
	)
}
