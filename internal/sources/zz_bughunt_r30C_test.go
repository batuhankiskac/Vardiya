package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/salary"
)

func r30cServe(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	t.Cleanup(srv.Close)
	return srv.URL
}

// Himalayas names the period of the pay; without it 60k a month is read as
// yearly pay and 22.50 an hour loses its cents.
func TestBughuntR30CHimalayasPayPeriod(t *testing.T) {
	for _, tc := range []struct {
		pay      string
		min, max float64
		period   string
	}{
		{`"minSalary":16000,"maxSalary":20000,"salaryPeriod":"monthly"`, 16000, 20000, salary.Month},
		{`"minSalary":22.5,"maxSalary":31.75,"salaryPeriod":"hourly"`, 22.5, 31.75, salary.Hour},
		{`"minSalary":1200,"maxSalary":1500,"salaryPeriod":"weekly"`, 1200, 1500, salary.Week},
		{`"minSalary":300,"maxSalary":400,"salaryPeriod":"daily"`, 300, 400, salary.Day},
		{`"minSalary":90000,"maxSalary":120000,"salaryPeriod":"annual"`, 90000, 120000, salary.Year},
		{`"minSalary":12000,"maxSalary":14000,"salaryPeriod":"annual"`, 12000, 14000, salary.Year},
		{`"minSalary":90000,"maxSalary":120000`, 90000, 120000, salary.Year},
	} {
		h := &Himalayas{BaseURL: r30cServe(t, `{"jobs":[{"title":"Nurse","companyName":"Acme","currency":"USD","guid":"https://x/1",`+tc.pay+`}]}`)}
		res, err := h.Fetch(context.Background(), http.DefaultClient, Request{})
		if err != nil || len(res.Jobs) != 1 {
			t.Fatal(res, err)
		}
		got, ok := salary.Parse(res.Jobs[0].SalaryText)
		if !ok || got.Min != tc.min || got.Max != tc.max || got.Period != tc.period {
			t.Errorf("%s: text %q read as %+v", tc.pay, res.Jobs[0].SalaryText, got)
		}
	}
	h := &Himalayas{BaseURL: r30cServe(t, `{"jobs":[{"title":"Nurse","companyName":"Acme","guid":"https://x/1","minSalary":null,"maxSalary":null,"salaryPeriod":"annual"}]}`)}
	if res, err := h.Fetch(context.Background(), http.DefaultClient, Request{}); err != nil || res.Jobs[0].SalaryText != "" {
		t.Errorf("no pay: %+v %v", res.Jobs, err)
	}
}

// RemoteOK is never empty: an answer without a posting is a fault, and an id
// may come as a number.
func TestBughuntR30CRemoteOKWithoutPostings(t *testing.T) {
	for _, body := range []string{`[]`, `null`, `[{"legal":"Please link back"}]`, `[{"legal":"x"},{"id":"1","title":"renamed field"}]`} {
		r := &RemoteOK{BaseURL: r30cServe(t, body)}
		if res, err := r.Fetch(context.Background(), http.DefaultClient, Request{}); err == nil {
			t.Errorf("%s: accepted as a good fetch of %d postings", body, len(res.Jobs))
		}
	}
	r := &RemoteOK{BaseURL: r30cServe(t, `[{"legal":"x"},{"id":1139015,"position":"Nurse","url":"https://remoteok.com/1"}]`)}
	if res, err := r.Fetch(context.Background(), http.DefaultClient, Request{}); err != nil || len(res.Jobs) != 1 || res.Jobs[0].SourceID != "1139015" {
		t.Errorf("numeric id: %+v %v", res.Jobs, err)
	}
}

// An offer open in several cities names all of them in "locations" only.
func TestBughuntR30CRecruiteeAllLocations(t *testing.T) {
	const ist = `{"city":"Istanbul","country":"Türkiye","country_code":"TR"}`
	const ank = `{"city":"Ankara","country":"Türkiye","country_code":"TR"}`
	for _, tc := range []struct{ offer, want string }{
		{`"city":"Istanbul","location":"Istanbul, İstanbul, Türkiye","locations":[` + ist + `,` + ank + `]`, "Istanbul, İstanbul, Türkiye / Ankara, Türkiye"},
		{`"city":"Istanbul","location":"Istanbul, Türkiye / Ankara, Türkiye","locations":[` + ist + `,` + ank + `]`, "Istanbul, Türkiye / Ankara, Türkiye"},
		{`"city":"Istanbul","location":"Istanbul, İstanbul, Türkiye","locations":[` + ist + `]`, "Istanbul, İstanbul, Türkiye"},
		{`"city":"Istanbul","location":"Remote job","remote":true,"locations":[` + ist + `]`, "Istanbul · Remote job"},
		{`"city":"Vancouver","location":"Vancouver, Canada","locations":[{"city":"Van","country":"Türkiye"}]`, "Vancouver, Canada / Van, Türkiye"},
		{`"city":"Istanbul","location":"Istanbul","locations":[{"city":"İstanbul","country":"Türkiye"}]`, "Istanbul"},
		{`"city":"","location":"Remote job","remote":true,"locations":null`, "Remote job"},
		{`"city":"Istanbul","location":"Istanbul","locations":[{"city":null,"country":null},` + ist + `]`, "Istanbul"},
	} {
		r := &Recruitee{BaseURLPattern: r30cServe(t, `{"offers":[{"id":1,"title":"Nurse","careers_url":"https://x/1",`+tc.offer+`}]}`) + "/%s"}
		res, err := r.Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "b"}})
		if err != nil || len(res.Jobs) != 1 || res.Jobs[0].LocationText != tc.want {
			t.Errorf("%s: %+v %v, want %q", tc.offer, res.Jobs, err, tc.want)
		}
	}
}

// "2027-01-31 00:00:00 +0300", as Ruby writes a time, is the whole 31st too.
func TestBughuntR30CWholeDaySpacedOffset(t *testing.T) {
	for in, want := range map[string]string{
		"2027-01-31 00:00:00 +0300": "2027-01-31", "2027-01-31 00:00:00 UTC": "2027-01-31", "2027-01-31T00:00:00+03:00": "2027-01-31",
		"2027-01-31 09:00:00 +0300": "2027-01-31 09:00:00 +0300", "2027-01-31 00:00:00 +0300 x": "2027-01-31 00:00:00 +0300 x",
	} {
		if got := wholeDay(in); got != want {
			t.Errorf("wholeDay(%q) = %q, want %q", in, got, want)
		}
	}
}
