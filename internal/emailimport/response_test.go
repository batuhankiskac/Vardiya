package emailimport

import (
	"os"
	"strings"
	"testing"
)

func parseTestMessage(t *testing.T, raw string) Message {
	t.Helper()
	m, err := ParseMessage([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestClassifyResponsePositives(t *testing.T) {
	loadMsg := func(name string) Message {
		t.Helper()
		raw, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		m, err := ParseMessage(raw)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	cases := []struct {
		name    string
		msg     Message
		want    ResponseKind
		company string // expected substring in some company hint
		title   string // expected normalized title when non-empty
	}{
		{"tr interview", loadMsg("response_interview.eml"), ResponseInterview, "acme", "Yazılım Stajyeri"},
		{"tr offer", loadMsg("response_offer.eml"), ResponseOffer, "globex", ""},
		{"tr rejected", loadMsg("response_rejected.eml"), ResponseRejected, "acme", ""},
		{"en received", loadMsg("response_received.eml"), ResponseReceived, "initech", "Data Analyst"},
		{
			"en interview",
			parseTestMessage(t, "From: Acme Corp Careers <careers@acme.com>\nSubject: Interview invitation – Software Engineer Intern\nDate: Mon, 11 Jan 2027 08:00:00 +0000\nContent-Type: text/plain\n\nHello,\nThank you for applying to the Software Engineer Intern position at Acme Corp.\nWe would like to invite you to an interview.\n"),
			ResponseInterview, "acme", "Software Engineer Intern",
		},
		{
			"en offer",
			parseTestMessage(t, "From: Initech Recruiting <recruiting@initech.com>\nSubject: Your offer letter\nDate: Mon, 11 Jan 2027 08:00:00 +0000\nContent-Type: text/plain\n\nWe are pleased to offer you the Data Analyst position at Initech. Please review the offer letter attached.\n"),
			ResponseOffer, "initech", "Data Analyst",
		},
		{
			"tr received",
			parseTestMessage(t, "From: Umbrella İnsan Kaynakları <ik@umbrella.com>\nSubject: Başvurunuz alındı\nDate: Mon, 11 Jan 2027 08:00:00 +0000\nContent-Type: text/plain\n\nUmbrella Teknoloji ekibine yaptığınız başvurunuz alınmıştır. Başvurunuz için teşekkür ederiz.\n"),
			ResponseReceived, "umbrella", "",
		},
		{
			"en rejected",
			parseTestMessage(t, "From: Umbrella Corp <hr@umbrella.com>\nSubject: Application update\nDate: Mon, 11 Jan 2027 08:00:00 +0000\nContent-Type: text/plain\n\nThank you for applying to the Software Engineer role at Umbrella Corp.\nUnfortunately, we are not moving forward with your application.\n"),
			ResponseRejected, "umbrella", "",
		},
		{
			"rejection after interviewing",
			parseTestMessage(t, "From: Acme HR <hr@acme.com>\nSubject: Your application\nContent-Type: text/plain\n\nThank you for interviewing with us at Acme. Unfortunately, we have decided to move forward with another candidate.\n"),
			ResponseRejected, "acme", "",
		},
		{
			"unable to offer is rejection",
			parseTestMessage(t, "From: Hooli HR <hr@hooli.com>\nSubject: Your application\nContent-Type: text/plain\n\nDear candidate, we are unable to offer you the position at this time. Thank you for your interest.\n"),
			ResponseRejected, "hooli", "",
		},
		{
			"en subject offer",
			parseTestMessage(t, "From: Acme HR <hr@acme.com>\nSubject: Offer – Software Engineer Intern\nContent-Type: text/plain\n\nCongratulations! Your offer package is attached.\n"),
			ResponseOffer, "acme", "",
		},
		{
			"invite with questions boilerplate",
			parseTestMessage(t, "From: Acme HR <hr@acme.com>\nSubject: Next steps\nContent-Type: text/plain\n\nWe would like to invite you to an interview for the Backend Intern role. If you have any questions, reply to this email.\n"),
			ResponseInterview, "acme", "",
		},
		{
			"offer phrased at interview",
			parseTestMessage(t, "From: Acme HR <hr@acme.com>\nSubject: Next steps\nContent-Type: text/plain\n\nWe are delighted to offer you an interview for the Software Engineer position at Acme.\n"),
			ResponseInterview, "acme", "",
		},
		{
			"would like to offer interview",
			parseTestMessage(t, "From: Acme HR <hr@acme.com>\nSubject: Next steps\nContent-Type: text/plain\n\nWe would like to offer you an interview for the Backend Intern role.\n"),
			ResponseInterview, "acme", "",
		},
		{
			"application received with interview mention",
			parseTestMessage(t, "From: Acme HR <hr@acme.com>\nSubject: Your application\nContent-Type: text/plain\n\nWe received your application for the Backend Intern position. You may be contacted for an interview.\n"),
			ResponseReceived, "acme", "",
		},
		{
			"offer with thanks for applying",
			parseTestMessage(t, "From: Initech Recruiting <recruiting@initech.com>\nSubject: Next steps\nContent-Type: text/plain\n\nThank you for applying to the Data Analyst position at Initech. We are pleased to offer you the Data Analyst position.\n"),
			ResponseOffer, "initech", "",
		},
		{
			"html only body",
			parseTestMessage(t, "From: Hooli Careers <careers@hooli.com>\nSubject: Interview invitation\nContent-Type: text/html; charset=UTF-8\n\n<html><body><p>We invite you to an interview for the Backend Intern role at Hooli.</p></body></html>\n"),
			ResponseInterview, "hooli", "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := ClassifyResponse(c.msg)
			if !ok {
				t.Fatalf("not classified: %+v", c.msg)
			}
			if got.Kind != c.want {
				t.Fatalf("kind = %q, want %q (resp=%+v)", got.Kind, c.want, got)
			}
			if got.Excerpt == "" {
				t.Error("missing excerpt")
			}
			if c.company != "" {
				found := false
				for _, h := range append([]string{got.Company}, got.CompanyHints...) {
					if strings.Contains(textnormFoldForTest(h), c.company) {
						found = true
					}
				}
				if !found {
					t.Errorf("company hints %v do not contain %q", append([]string{got.Company}, got.CompanyHints...), c.company)
				}
			}
			if c.title != "" && got.Title != c.title {
				t.Errorf("title = %q, want %q", got.Title, c.title)
			}
		})
	}
}

// textnormFoldForTest keeps the test file free of an import solely for one call.
func textnormFoldForTest(s string) string { return normWords(s) }

func TestClassifyResponseNegatives(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{
			"newsletter",
			"From: Career Weekly <news@careerweekly.example>\nSubject: Weekly Career Newsletter\nContent-Type: text/plain\n\nTop interview tips and special offers on our courses. Subscribe now!\n",
		},
		{
			"job alert with role title",
			"From: LinkedIn <jobalerts-noreply@linkedin.com>\nSubject: Alert\nContent-Type: text/plain\n\nMülakat Asistanı\nAcme\nİstanbul\nView job: https://www.linkedin.com/comm/jobs/view/3999999999/?trackingId=1\nYazılım Stajyeri\nGlobex\nAnkara\nView job: https://www.linkedin.com/comm/jobs/view/3999999998/?trackingId=2\n",
		},
		{
			"generic friend mail",
			"From: Ali <ali@gmail.com>\nSubject: Selam\nContent-Type: text/plain\n\nYarın görüşmek ister misin? Kahve içelim.\n",
		},
		{
			"cancelled interview",
			"From: Acme HR <hr@acme.com>\nSubject: Mülakat iptali\nContent-Type: text/plain\n\nMerhaba, mülakatınız iptal edildi. Yeni tarih için bize dönebilirsiniz.\n",
		},
		{
			"rescheduled interview",
			"From: Acme HR <hr@acme.com>\nSubject: Your interview has been rescheduled\nContent-Type: text/plain\n\nYour interview has been rescheduled to next week. We invite you to confirm the new time.\n",
		},
		{
			"withdrawn offer",
			"From: Globex HR <hr@globex.com>\nSubject: Teklif hakkında\nContent-Type: text/plain\n\nMerhaba, teklifimiz geri çekildi. İlginiz için teşekkürler.\n",
		},
		{
			"application update",
			"From: Acme HR <hr@acme.com>\nSubject: Application status update\nContent-Type: text/plain\n\nThis is an update: your application is under review.\n",
		},
		{
			"marketing offer with discount",
			"From: Shop <sales@shop.example>\nSubject: Special offer\nContent-Type: text/plain\n\nMaalesef bu hafta indirimli kurslarımız var. Hemen kayıt olun!\n",
		},
		{
			"rescheduled interview with unfortunately",
			"From: Acme HR <hr@acme.com>\nSubject: Interview reschedule\nContent-Type: text/plain\n\nUnfortunately, your interview has been rescheduled to next week. We will confirm a new time.\n",
		},
		{
			"tr interview update with maalesef",
			"From: Acme HR <hr@acme.com>\nSubject: Mülakat güncellemesi\nContent-Type: text/plain\n\nMaalesef mülakatınız ertelendi. Yeni tarih için bize dönün.\n",
		},
		{
			"generic thanks without application",
			"From: Dentist <clinic@dentist.example>\nSubject: Randevu\nContent-Type: text/plain\n\nMaalesef yarın için uygun saatimiz yok.\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := parseTestMessage(t, c.raw)
			if r, ok := ClassifyResponse(m); ok {
				t.Fatalf("false positive: %+v", r)
			}
		})
	}
}

func TestClassifyResponseExcerptBounded(t *testing.T) {
	m := parseTestMessage(t, "From: Acme <hr@acme.com>\nSubject: Başvurunuz alındı\nContent-Type: text/plain\n\n"+strings.Repeat("Başvurunuz alındı. ", 100))
	r, ok := ClassifyResponse(m)
	if !ok || r.Kind != ResponseReceived {
		t.Fatalf("got %+v ok=%v", r, ok)
	}
	if n := len([]rune(r.Excerpt)); n > 401 {
		t.Fatalf("excerpt too long: %d runes", n)
	}
}
