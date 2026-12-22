package emailimport

import "testing"

func r17aKind(subject, body string) ResponseKind {
	r, ok := ClassifyResponse(Message{Subject: subject, Text: body, From: "hr@acme.com"})
	if !ok {
		return ""
	}
	return r.Kind
}

// Regression of EM-38: a deadline or a condition is no rejection.
func TestBughuntR17AMayOfferOtherIsNoRejection(t *testing.T) {
	for _, c := range [][2]string{
		{"Your offer from Acme", "We have not heard back from you regarding the offer we sent last week. If you do not reply by Friday, we will offer the position to another candidate."},
		{"Your application at Acme", "Please complete the assessment by Friday. If you do not, we may offer the place to another candidate."},
		{"Your application at Acme", "We received your application. If the first candidate declines, we will offer the position to another candidate."},
	} {
		if k := r17aKind(c[0], c[1]); k == ResponseRejected {
			t.Errorf("read as a rejection: %s", c[1])
		}
	}
}

// Regression of EM-41: a decision on this application that mentions all
// applications is left out.
func TestBughuntR17ARejectionNamingAllApplications(t *testing.T) {
	for _, body := range []string{
		"Her başvuruyu titizlikle inceledik ancak maalesef sizinle ilerleyemiyoruz.",
		"Tüm başvuruları değerlendirdik ve maalesef başvurunuza olumlu yanıt veremiyoruz.",
	} {
		if k := r17aKind("Başvurunuz hakkında", body); k != ResponseRejected {
			t.Errorf("got %q: %s", k, body)
		}
	}
}

// Regression of EM-40.
func TestBughuntR17AOfferAlsoMadeToOthers(t *testing.T) {
	if k := r17aKind("İş teklifi", "Size Veri Analisti pozisyonu için iş teklifi sunuyoruz. Teklifimizi başka adaylara da ilettik."); k != ResponseOffer {
		t.Errorf("got %q", k)
	}
}
