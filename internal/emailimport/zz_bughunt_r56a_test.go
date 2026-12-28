package emailimport

import "testing"

// A few days in the kitchen are a try-out, whatever stands beside "trial".
func TestR56ATryOutIsNoOffer(t *testing.T) {
	for _, c := range []struct {
		offer bool
		end   string
	}{
		{true, "as a Chef."}, // control
		{true, "as a Paralegal on our trial preparation team."},   // control
		{true, "as a Chef on a three-month trial with full pay."}, // control
		{true, "as a Site Manager for a vaccine trial in May."},   // control
		{false, "as a Chef for a paid trial on Monday."},          // control
		{false, "as a Chef for our trial on Monday."},             // control
		{false, "as a Teacher for a trial lesson on Monday."},     // control
		{false, "as a Teacher for our trial lesson on Monday."},
		{false, "as a Chef for our trial evening on Friday."},
		{false, "as a Waiter for our trial week."},
		{false, "as a Chef for our unpaid trial lasting two hours."},
		{false, "as a Chef for our trial of four hours."},
		{false, "as a Chef for a one-week trial in our kitchen."},
		{false, "as a Driver for a road risk assessment on Monday."},
	} {
		r, _ := ClassifyResponse(Message{From: "hr@acme.com", FromName: "Acme HR", Subject: "Your application",
			Text: "We are pleased to offer you the opportunity to join our team " + c.end + " You will receive your offer letter tomorrow."})
		if (r.Kind == ResponseOffer) != c.offer {
			t.Errorf("%q is %q, offer: want %v", c.end, r.Kind, c.offer)
		}
	}
}
