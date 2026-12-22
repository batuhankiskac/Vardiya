package emailimport

import "testing"

type r18bMail struct {
	subject, text string
	want          ResponseKind // "" = no outcome
}

func r18bRun(t *testing.T, cases []r18bMail) {
	t.Helper()
	for _, c := range cases {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: c.subject, Text: c.text})
		if r.Kind != c.want {
			t.Errorf("%q = %q, want %q", c.text, r.Kind, c.want)
		}
	}
}

// Regression against origin/main: a rejection whose sentence also says "only"
// or "all candidates" is dropped as boilerplate.
func TestBughuntR18BRejectionLeftOut(t *testing.T) {
	r18bRun(t, []r18bMail{
		{"Your application", "Unfortunately, only shortlisted candidates will be invited to an interview and your application was not selected.", ResponseRejected},
		{"Your application", "Unfortunately, we can only invite a limited number of candidates to interview and you have not been shortlisted.", ResponseRejected},
		{"Your application", "Unfortunately, we cannot invite all candidates to interview. After careful review, your application has not been successful.", ResponseRejected},
		{"Your application", "Unfortunately, we can't invite every candidate to an interview. We have chosen to continue with other profiles.", ResponseRejected},
		{"Başvurunuz", "Maalesef her adaya olumlu yanıt veremiyoruz. Başvurunuz uygun bulunmamıştır.", ResponseRejected},
		{"Başvurunuz", "Maalesef tüm adaylarımıza mülakat imkânı sunamıyoruz. Başvurunuz bu aşamada olumlu değerlendirilememiştir.", ResponseRejected},
		{"Başvurunuz", "Maalesef sadece uygun adaylarla iletişime geçebiliyoruz ve başvurunuz uygun bulunmamıştır.", ResponseRejected},
	})
}

// Regression against origin/main: "whether or not you have been selected".
func TestBughuntR18BWhetherOrNot(t *testing.T) {
	r18bRun(t, []r18bMail{
		{"Application received", "We have received your application. We will let you know whether or not you have been selected for an interview.", ResponseReceived},
		{"Application received", "Thank you for applying. We will inform you whether or not you have been shortlisted.", ResponseReceived},
	})
}

// Regression against origin/main: an invitation that says how few were chosen.
func TestBughuntR18BInviteFewSelected(t *testing.T) {
	r18bRun(t, []r18bMail{
		{"Next steps", "Only a few candidates were selected, and we are happy to invite you to an interview.", ResponseInterview},
		{"Next steps", "Congratulations! As one of only 20 selected candidates, we would like to invite you to an interview.", ResponseInterview},
		{"Mülakat", "Yalnızca 10 aday seçildi ve sizi mülakata davet etmek istiyoruz.", ResponseInterview},
	})
}

// Wrong in both versions: a limit next to an invitation or an offer.
func TestBughuntR18BSoftWordInPositive(t *testing.T) {
	r18bRun(t, []r18bMail{
		{"Interview with Initech", "We would like to invite you to an interview. Unfortunately, we cannot cover travel expenses.", ResponseInterview},
		{"Mülakat daveti", "Sizi 20 Ocak tarihinde ofisimize mülakata davet ediyoruz. Maalesef yol masraflarını karşılayamıyoruz.", ResponseInterview},
		{"Offer", "We are pleased to offer you the Data Analyst position. Unfortunately, we cannot match your salary expectation.", ResponseOffer},
		{"Interview", "Sorry to keep you waiting. Unfortunately Tuesday is fully booked, but we can offer you an interview on Thursday at 15:00.", ResponseInterview},
	})
}

// Wrong in both versions: "no news by then means no" in an acknowledgement.
func TestBughuntR18BNoNewsMeansNo(t *testing.T) {
	r18bRun(t, []r18bMail{
		{"Application confirmation", "Thank you for applying. If you have not heard from us within three weeks, your application has unfortunately been unsuccessful.", ResponseReceived},
		{"Başvurunuz alındı", "Başvurunuz alınmıştır. 3 hafta içinde dönüş almamanız durumunda başvurunuzun olumsuz değerlendirildiğini kabul edebilirsiniz.", ResponseReceived},
	})
}

// Wrong in both versions: rejections read as an offer or an interview.
func TestBughuntR18BRejectionAsPositive(t *testing.T) {
	r18bRun(t, []r18bMail{
		{"Staj başvurunuz", "Bu dönem için staj teklifi yapamayacağımızı üzülerek bildiririz.", ResponseRejected},
		{"Your application", "We've filled the position with an internal candidate. If you're interested in other roles, we'd be happy to schedule an interview for a different team in the future.", ResponseRejected},
		{"Başvurunuz", "Üzülerek bildiririz ki mülakat için seçilmediniz. Uygun bir pozisyon açılırsa sizi mülakata davet edeceğiz.", ResponseRejected},
	})
}

// Not recognised in both versions: everyday rejection wording.
func TestBughuntR18BCommonRejections(t *testing.T) {
	r18bRun(t, []r18bMail{
		{"Your application", "Thank you for your time. We have decided to pursue other candidates.", ResponseRejected},
		{"Your application", "While your background is impressive, we have chosen to proceed with another candidate for this role.", ResponseRejected},
		{"Your application", "This position has now been filled. We encourage you to apply for other roles.", ResponseRejected},
		{"Your application", "We have decided not to pursue your application further.", ResponseRejected},
		{"Your application", "Your application is no longer under consideration.", ResponseRejected},
		{"Başvurunuz hakkında", "Yaptığımız değerlendirme sonucunda başvurunuza olumlu yanıt veremeyeceğimizi üzülerek bildiririz.", ResponseRejected},
		{"Başvurunuz hk.", "Başvurunuzu özenle inceledik ancak bu pozisyon için farklı adaylarla ilerleme kararı aldık.", ResponseRejected},
		{"Mülakat sonucunuz", "Değerlendirmelerimiz sonucunda başka bir aday ile devam etmeye karar verdik.", ResponseRejected},
	})
}
