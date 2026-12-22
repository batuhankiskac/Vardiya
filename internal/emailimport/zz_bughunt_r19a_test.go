package emailimport

import (
	"strings"
	"testing"
	"time"
)

func r19aCheck(t *testing.T, cases [][3]string) {
	t.Helper()
	for _, c := range cases {
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: c[1], Text: c[2]})
		got := string(r.Kind)
		if !ok {
			got = "none"
		}
		if got != c[0] {
			t.Errorf("got %s, want %s: %s | %s", got, c[0], c[1], c[2])
		}
	}
}

// Round 18 dropped a sentence with a decision when it also spoke of later contact.
func TestBughuntR19ADecisionBesideLaterContact(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"rejected", "Your application", "We have decided to move forward with other candidates, but if we have a role that suits you we will be in touch."},
		{"rejected", "Your application", "Thank you for applying. We will not be moving forward with your application, but if we see a better fit in the future we will reach out."},
		{"rejected", "Your application", "Although you have not been selected for this role, we may contact you for others."},
		{"rejected", "Your application", "We have decided not to move forward with your application, although we may contact you to discuss other roles."},
		{"rejected", "Your application", "Thank you for applying. Unfortunately, you were not shortlisted, but if we need more people we'll be in touch."},
	})
}

// "After careful consideration" is not a decision that is still to come.
func TestBughuntR19AAfterConsideration(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"rejected", "Your application", "Thank you for applying. After careful consideration, we have decided to pursue other candidates."},
		{"rejected", "Your application", "After reviewing all applications, the position has been filled."},
		{"rejected", "Your application", "We have decided to continue with other candidates; if you have any questions, please let us know."},
		{"received", "Your application", "Thank you for applying. Once the role has been filled, we will email all applicants."},
		{"received", "Your application", "Thank you for applying. We review applications until the position is filled."},
	})
}

// A detail of the position beside an offer or an invitation is no rejection.
func TestBughuntR19AUnfortunateDetail(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"offer", "Job offer", "We are happy to offer you the position. Unfortunately, the position does not include a company car."},
		{"interview", "Interview", "We would like to invite you to an interview. Unfortunately, the position is not remote."},
		{"interview", "Mülakat daveti", "Sizi mülakata davet ediyoruz. Maalesef pozisyonumuz uzaktan çalışmaya uygun değildir."},
		// ... but these are.
		{"rejected", "Interview request", "Unfortunately, the position has gone to someone more senior."},
		{"rejected", "Interview follow-up", "We appreciated your time during the interview we scheduled last week. Unfortunately, the answer is no this time."},
		{"rejected", "Interview outcome", "Unfortunately we cannot schedule an interview with you."},
		{"rejected", "Mülakat sonucu", "Ne yazık ki pozisyon için size bir iş teklifi iletemeyeceğiz."},
	})
}

// A rejection as a mere possibility is none.
func TestBughuntR19APossibleRejection(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"received", "Application received", "Thank you for applying. If we are not moving forward, you will hear from us by email."},
		{"received", "Application received", "Thank you for applying. In case we decide to move forward with other candidates, we will inform you."},
		{"received", "Application received", "Thank you for applying. Candidates not selected will receive an email."},
		{"received", "Application received", "We have received your application and will let you know if you are not selected."},
		{"received", "Application received", "Thank you for applying. Unfortunately, we are not able to respond to every application personally."},
		{"received", "Başvurunuz alındı", "Başvurunuz alınmıştır. Başvurunuz olumsuz değerlendirilirse size e-posta göndereceğiz."},
		{"received", "Başvurunuz alındı", "Başvurunuz alınmıştır. Başvurunuz reddedilirse bilgilendirileceksiniz."},
		{"offer", "Job offer", "We are pleased to offer you the position. Please reply by Friday, otherwise we will move forward with other candidates."},
		{"interview", "Next steps", "We'd like to invite you to an interview, and we will tell you afterwards if you are not selected."},
		{"none", "Eksik belge", "Transkriptinizi göndermemeniz halinde başvurunuz reddedilecektir."},
		{"none", "Missing documents", "We cannot proceed with your application until we receive your student certificate."},
		{"none", "Missing documents", "We will not be able to proceed with your application if we do not receive your documents by Friday."},
	})
}

func TestBughuntR19APlainRejections(t *testing.T) {
	r19aCheck(t, [][3]string{
		{"rejected", "Mülakat sonucu", "Pozisyon için teklifimizi farklı bir adaya yaptık."}, // was an offer
		{"rejected", "Your application", "Thank you for applying. We are unable to proceed with your application at this time."},
		{"rejected", "Your application", "Your application was not successful this time."},
		{"rejected", "Başvurunuz", "Başvurunuz için teşekkür ederiz, ancak bu pozisyon için sizinle ilerleyemeyeceğiz."},
		{"rejected", "Başvurunuz", "Başvurunuz için teşekkür ederiz. Başvurunuz olumsuz sonuçlanmıştır, uygun bir pozisyon açılması durumunda sizi mülakata davet edeceğiz."},
	})
}

// A line above the greeting ("If you cannot view this mail ...") has no full
// stop and is not a condition for the decision below it.
func TestBughuntR19APreheader(t *testing.T) {
	for _, m := range []Message{
		{Text: "If you cannot view this email click here\nDear Deniz,\nyou have not been selected for this role."},
		{HTML: "<p>If you cannot view this email click here</p><p>Hi Deniz,</p><p>We will not be moving forward with your application.</p>"},
		{HTML: "<div>Bu e-postayı görüntüleyemiyorsanız tıklayın</div><p>Merhaba Deniz,</p><p>Bu pozisyon için seçilmediniz.</p>"},
		{Text: "We will not be moving forward with your application.\n\nOn Mon, 5 Jan 2026 at 10:00, Deniz <deniz@example.com> wrote:\n> I would like to confirm the interview."},
	} {
		m.From, m.Subject = "hr@acme.com", "Your application"
		if r, _ := ClassifyResponse(m); r.Kind != ResponseRejected {
			t.Errorf("got %q for %q%q", r.Kind, m.Text, m.HTML)
		}
	}
}

func TestBughuntR19ALongText(t *testing.T) {
	start := time.Now()
	ClassifyResponse(Message{Subject: "Your application", Text: strings.Repeat("candidates who not selected cannot offer position until ", 10000)})
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %v", d)
	}
}
