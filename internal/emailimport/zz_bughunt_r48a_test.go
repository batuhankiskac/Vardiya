package emailimport

import "testing"

func TestBughuntR48OpportunityToJoinIsAnOffer(t *testing.T) {
	for _, c := range [][2]string{
		{"offer", "We are pleased to offer you the position of Nurse. You will receive your offer letter tomorrow."},                                      // control
		{"interview", "We are pleased to offer you an interview on 5 January. You will receive an offer letter within a week of a successful interview."}, // control
		{"offer", "We are pleased to offer you the opportunity to join Acme as a Nurse. You will receive your offer letter tomorrow."},
		{"offer", "We are delighted to offer you the opportunity to join our team in the position of Nurse. HR will send you the offer letter this week."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application", Text: c[1]})
		if string(r.Kind) != c[0] {
			t.Errorf("%q is %q, want %q", c[1], r.Kind, c[0])
		}
	}
}
