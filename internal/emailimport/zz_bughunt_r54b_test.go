// file: internal/emailimport/zz_bughunt_r54b_test.go
package emailimport

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A small employer writes from its free mail address.
func TestR54BFreeMailOfOtherCountries(t *testing.T) {
	targets := []model.ResponseTarget{{JobID: 1, Title: "Care Assistant", Company: "Riverside Care Home", State: "applied"}}
	for _, from := range []string{"hotmail.com", "gmail.com", "hotmail.co.uk", "yahoo.co.uk", "live.co.uk"} {
		m := Message{From: "jane.smith71@" + from, FromName: "Jane Smith", Subject: "Interview",
			Text: "Hello,\n\nThank you for your application. We would like to invite you to an interview at Riverside Care on Monday at 10 am.\n\nJane"}
		r, ok := ClassifyResponse(m)
		if !ok || r.Kind != ResponseInterview {
			t.Fatalf("control: %+v %v", r, ok)
		}
		if _, ok, _ := MatchResponseTarget(r, m, targets); !ok {
			t.Errorf("%s: not matched, hints %q", from, r.CompanyHints)
		}
	}
}
