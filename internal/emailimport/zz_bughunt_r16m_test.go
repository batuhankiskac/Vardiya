package emailimport

import "testing"

// Neighbours of the round 16 wording rules, in both directions.
func TestBughuntR16MOfferNeighbours(t *testing.T) {
	for _, c := range []struct {
		body string
		want ResponseKind
	}{
		{"Thank you for your interest. We have decided to offer the role to another candidate.", ResponseRejected},
		{"Thank you for interviewing. We will offer the role to another candidate.", ResponseRejected},
		{"Thank you for interviewing. The position has been offered to someone else.", ResponseRejected},
		{"We would like to offer you the position of Data Analyst, valid until Friday, after which we may offer it to another candidate.", ResponseOffer},
		{"Size Veri Analisti pozisyonu için iş teklifi sunmak istiyoruz.", ResponseOffer},
		{"Başvurunuz için teşekkür ederiz. Tüm adaylara dönüş yapamıyoruz, ancak başvurunuz olumsuz sonuçlanmıştır.", ResponseRejected},
		{"Your application has been received. Unfortunately we cannot reply to every applicant.", ResponseReceived},
	} {
		r16a(t, c.want, "Your application", c.body)
	}
}
