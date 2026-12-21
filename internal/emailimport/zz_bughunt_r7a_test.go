package emailimport

import "testing"

func r7(t *testing.T, name, subj, body string, want ResponseKind) {
	t.Run(name, func(t *testing.T) {
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: subj, Text: body})
		if r.Kind != want {
			t.Errorf("got %q ok=%v want %q", r.Kind, ok, want)
		}
	})
}

func TestBughuntR7ANegatedOffer(t *testing.T) {
	s := "Your application"
	r7(t, "atthistime", s, "Dear Ada,\n\nThank you for interviewing with us. After careful consideration, we are not able at this time to extend you an offer of employment.\n\nBest regards", ResponseRejected)
	r7(t, "unable", s, "Thank you for your time. We are unable at this time to make you a job offer.", ResponseRejected)
	r7(t, "willnot", s, "Thank you for your time. We will not, at this point, be extending you a job offer.", ResponseRejected)
	r7(t, "invite", s, "Thank you for your interest. We are not able at this stage to invite you to an interview.", ResponseRejected)
	// These three were rejections at 67d343c.
	r7(t, "reg-cannot", s, "Thank you for interviewing with us. We cannot at this time extend you an offer of employment.", ResponseRejected)
	r7(t, "reg-formally", s, "Thank you for meeting the team. We are unable to formally extend a job offer.", ResponseRejected)
	r7(t, "reg-ready", s, "Thank you for meeting the team. We are not ready to make you a job offer.", ResponseRejected)
}

func TestBughuntR7AInviteThenCondition(t *testing.T) {
	r7(t, "en", "Thank you for applying to Acme", "Thank you for applying to Acme.\n\nWe would be happy to invite you to an interview if your profile matches our requirements.", ResponseReceived)
	r7(t, "en2", "Thank you for applying to Acme", "Thank you for applying. We will be happy to invite you to an interview if you are shortlisted.", ResponseReceived)
}

func TestBughuntR7AFraudJobs(t *testing.T) {
	r7(t, "intern", "Interview invitation - Fraud Prevention Intern", "Dear Ada,\n\nWe are delighted to invite you to an interview for the Fraud Prevention Intern position.\n\nKind regards", ResponseInterview)
	r7(t, "assoc", "Fraud Operations Associate", "We are delighted to invite you to an interview for the Fraud Operations Associate position.", ResponseInterview)
	r7(t, "tr", "Başvurunuz", "Dolandırıcılık Önleme Stajyeri pozisyonu için sizi mülakata davet ediyoruz.", ResponseInterview)
	r7(t, "rej", "Your application", "Thank you for your interest in the Fraud Prevention Intern position, but we have decided not to move forward with your application.", ResponseRejected)
}

func TestBughuntR7ATimeCondition(t *testing.T) {
	r7(t, "tr1", "Acme mülakat", "Merhaba Ada,\n\nSizinle bir mülakat planlamak istiyoruz, uygun olduğunuz saatleri iletirseniz seviniriz.", ResponseInterview)
	r7(t, "tr2", "Acme başvurunuz", "Merhaba Ada,\n\nSizi mülakata davet etmekten mutluluk duyarız, Salı günü uygunsanız lütfen bize bildirin.", ResponseInterview)
	r7(t, "en1", "Your application", "You have been selected for an interview, please let us know if Tuesday at 10:00 works for you.", ResponseInterview)
	r7(t, "en2", "Your application", "We would like to schedule an interview with you; please let me know if Tuesday is suitable.", ResponseInterview)
	r7(t, "en3", "Your application", "Congratulations, you have been shortlisted and we want to invite you to an interview. Let us know if Tuesday works.", ResponseInterview)
}
