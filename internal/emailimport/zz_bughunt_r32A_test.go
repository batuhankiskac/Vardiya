package emailimport

import "testing"

// From round 31: only the first line of a link came through, but some mails
// are one large link (or have a link that is never closed).
func TestBughuntR32AMailInsideALink(t *testing.T) {
	for want, body := range map[ResponseKind]string{
		ResponseRejected:  `<a href="https://acme.com"><table><tr><td><p>Dear Sam,</p><p>Unfortunately we will not be moving forward with your application for the nurse role.</p></td></tr></table></a>`,
		ResponseInterview: `<p>Acme HR</p><a href="https://acme.com"><img src="logo.png"><div>Dear Sam,</div><div>We would like to invite you to an interview for the nurse position.</div><div>Best, Acme</div>`,
	} {
		r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application", HTML: "<html><body>" + body + "</body></html>"})
		if !ok || r.Kind != want {
			t.Errorf("got %v %q, want %q", ok, r.Kind, want)
		}
	}
}

// From round 31: cards in a link and postings without a blank line above.
func TestBughuntR32AAlertFields(t *testing.T) {
	link := `<a href="` + r31cLI + `">`
	nurse := [3]string{"Nurse", "Acme Hospital", "Ankara"}
	for name, c := range map[string]struct {
		body string
		want [3]string
	}{
		"break in the title":    {link + `Nurse<br>(m/f/d)</a><p>Acme Hospital</p><p>Ankara</p>`, [3]string{"Nurse (m/f/d)", "Acme Hospital", "Ankara"}},
		"title over two lines":  {link + `Senior Nurse -<br>Night Shift</a><p>Acme Hospital</p><p>Ankara</p>`, [3]string{"Senior Nurse - Night Shift", "Acme Hospital", "Ankara"}},
		"separators in a card":  {link + `<table><tr><td>Nurse</td><td>|</td><td>Acme Hospital</td><td>|</td><td>Ankara</td></tr></table></a>`, nurse},
		"bullet after title":    {link + `<p>Nurse</p><p>•</p><p>Acme Hospital</p><p>Ankara</p></a>`, nurse},
		"rating after employer": {link + `<p>Acme Hospital</p><p>4.1 ★</p><p>Nurse</p><p>Ankara</p></a>`, nurse},
		"employer after break":  {link + `Nurse<br>Acme Hospital<br>Ankara</a>`, nurse},
		"greeting above":        {"Merhaba Deniz,\nNurse\nAcme Hospital\nAnkara\nİlanı gör: " + r31cLI, nurse},
		"sentence above":        {"We found new jobs for you.\nNurse\nAcme Hospital\nAnkara\nView job: " + r31cLI, nurse},
		"note below":            {"Nurse\nAcme Hospital\nAnkara\nThis company is actively hiring.\nView job: " + r31cLI, nurse},
	} {
		ms, err := ParseInput([]byte(c.body))
		if err != nil {
			t.Fatal(err)
		}
		got := Extract(ms)
		if len(got) != 1 || ([3]string{got[0].Title, got[0].Company, got[0].Location}) != c.want {
			t.Errorf("%s: %+v, want %q", name, got, c.want)
		}
	}
}

func TestBughuntR32AUnfortunately(t *testing.T) {
	for _, c := range [][3]string{
		{"rejected", "Garson", "Merhaba, maalesef kadromuz şimdilik tam. İlginize teşekkürler."},
		{"rejected", "Garson", "Maalesef kadromuz tam, ilginiz için teşekkürler."},
		{"rejected", "Garson", "Merhaba, maalesef kadro şu an tam."},
		{"none", "Kadro bilgisi", "Merhaba, maalesef kadrolu tam zamanlı değil, sözleşmeli çalışıyoruz. Sizin için uygun mu?"},
		{"none", "Kadro", "Merhaba, maalesef kadromuz yeni tam gün düzenine geçti, başvuru formunu yeniden göndereceğiz."},
		{"rejected", "Kasiyer", "Merhaba, maalesef sizi bu pozisyon için uygun görmedik."},
		{"rejected", "Başvurunuz", "Maalesef sizi uygun bulmuyoruz."},
		{"rejected", "Kasiyer", "Maalesef başvurunuzu bu pozisyon için uygun görmemekteyiz."},
		{"rejected", "Kasiyer", "Maalesef profiliniz uygun bulunmamıştır."},
		{"none", "Maaş", "Merhaba, maalesef ilanda yazan maaşı uygun bulmayan adaylar oluyor; sizin beklentiniz nedir?"},
		{"none", "Mülakat saati", "Merhaba, maalesef pazartesi müsait değiliz; salı gününü uygun görmeniz durumunda aday havuzundaki görüşmenizi öğleden sonra yapalım."},
		{"rejected", "Your interview", "Hi Sam, unfortunately the feedback from the client was not good, so they will not take it further."},
		{"rejected", "Your interview", "Hi Sam, unfortunately the interview feedback wasn't very good and the client has said no."},
		{"none", "Trial shift", "Hi Sam, unfortunately the feedback form for the trial shift is not a good one, sorry about the layout. Please fill it in anyway for the role."},
	} {
		if got := r31Kind(c[1], c[2]); got != c[0] {
			t.Errorf("got %s, want %s: %s | %s", got, c[0], c[1], c[2])
		}
	}
}
