package emailimport

import "testing"

func r6(t *testing.T, subj, body string, want ResponseKind) {
	t.Helper()
	r, ok := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: subj, Text: body})
	if !ok || r.Kind != want {
		t.Errorf("%q: got %q ok=%v, want %q", body, r.Kind, ok, want)
	}
}

func TestBughuntR6ANegatedIdiom(t *testing.T) {
	r6(t, "Your application at Acme", "Congratulations! We couldn't be happier to extend you an offer for the Backend Developer position.", ResponseOffer)
	r6(t, "Your application at Acme", "We can't wait to invite you to an interview for the Backend Developer position.", ResponseInterview)
}

func TestBughuntR6AConditionalInvite(t *testing.T) {
	r6(t, "Başvurunuz hakkında", "Merhaba,\n\nSizi mülakata davet etmek istiyoruz, uygun olduğunuz saatleri paylaşırsanız seviniriz.", ResponseInterview)
	r6(t, "Your application", "Hi,\n\nWe would like to invite you to an interview, please let us know if Tuesday at 10:00 is suitable for you.", ResponseInterview)
}

func TestBughuntR6AFraudAnalyst(t *testing.T) {
	r6(t, "Your application", "We would like to invite you to an interview for the Fraud Analyst position.", ResponseInterview)
	r6(t, "Your application", "Unfortunately we will not be moving forward with your application for the Fraud Analyst role.", ResponseRejected)
}

func TestBughuntR6AQuotedEncodedName(t *testing.T) {
	m, err := ParseMessage([]byte("From: \"=?UTF-8?B?w5Z6Z8O8ciBZYXrEsWzEsW0=?=\" <ik@ozgur.com.tr>\r\nSubject: x\r\nDate: Mon, 21 Dec 2026 10:00:00 +0300\r\n\r\nhi\r\n"))
	if err != nil || m.FromName != "Özgür Yazılım" {
		t.Errorf("FromName = %q %v", m.FromName, err)
	}
}
