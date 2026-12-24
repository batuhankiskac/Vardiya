package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/salary"
)

// Hourly pay worked out from a yearly one has three decimals ("28.125").
func TestBughuntR33CHourlyDecimals(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"a","text":"Nurse","hostedUrl":"https://jobs.lever.co/x/a",
			"salaryRange":{"min":28.125,"max":31.25,"currency":"USD","interval":"per-hour-wage"}}]`))
	}))
	defer srv.Close()
	res, err := (&Lever{BaseURL: srv.URL}).Fetch(context.Background(), srv.Client(), Request{Company: model.Company{Board: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{res.Jobs[0].SalaryText, salaryText(28.125, 31.25, "USD") + " per hour"} {
		r, ok := salary.Parse(text)
		if !ok || r.Min != 28.13 || r.Max != 31.25 || r.Period != salary.Hour {
			t.Errorf("%q = %+v %v", text, r, ok)
		}
	}
	if s := salaryText(52500, 60000, "EUR"); s != "EUR 52500 - 60k" {
		t.Errorf("whole amounts changed: %q", s)
	}
}

// "Home office" is work from home; the "office" in it made it on site.
func TestBughuntR33CHomeOffice(t *testing.T) {
	for s, want := range map[string]model.Remote{
		"Home Office": model.RemoteRemote, "Home Ofis": model.RemoteRemote, "home-office": model.RemoteRemote,
		"Hybrid (2 days home office)": model.RemoteHybrid, "Hibrit / home office": model.RemoteHybrid,
		"Office": model.RemoteOnsite, "Ofis": model.RemoteOnsite, "In-office": model.RemoteOnsite, "Head office": model.RemoteOnsite,
	} {
		if got := remoteFromText(s); got != want {
			t.Errorf("%q = %q, want %q", s, got, want)
		}
	}
}
