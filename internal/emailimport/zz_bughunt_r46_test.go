package emailimport

import "testing"

func TestR46OfferWithLetterToFollow(t *testing.T) {
	for _, c := range [][3]string{
		{"offer", "Job offer", "Congratulations! You got the job. You will receive the offer letter shortly."},      // control
		{"offer", "Offer", "We are delighted to offer you the position. You will receive your offer letter today."}, // control
		{"", "Offer", "We will send your offer letter next week."},                                                  // control
		{"", "Offer", "Your offer letter is being drafted."},                                                        // control
		{"offer", "Your offer", "We are pleased to extend an offer to you. We will send you the formal offer letter within 24 hours."},
		{"offer", "Job offer", "Great news! You got the job. You will receive the offer letter shortly."},
		{"offer", "Offer", "We are happy to inform you that you have been hired. HR will email you the offer letter."},
		{"offer", "İş teklifi", "Teklifiniz onay sürecinden geçti ve ektedir. İmzalayıp gönderebilirsiniz."},
		{"", "Offer", "Your offer letter is being generated."},
		{"", "Offer", "An offer letter is being created for you."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: c[1], Text: c[2]})
		if string(r.Kind) != c[0] {
			t.Errorf("%q | %q is %q, want %q", c[1], c[2], r.Kind, c[0])
		}
	}
}
