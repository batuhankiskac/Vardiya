package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r47Fetch(t *testing.T, mk func(base string) Source, h http.HandlerFunc) []RawJob {
	t.Helper()
	srv := httptest.NewServer(h)
	defer srv.Close()
	res, err := mk(srv.URL).Fetch(context.Background(), srv.Client(), Request{Company: model.Company{Board: "acme"}})
	if err != nil {
		t.Fatal(err)
	}
	return res.Jobs
}

func r47Body(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, s) }
}

// Two employer-defined fields; the second is no employment type.
func TestBughuntR47GreenhouseMetadata(t *testing.T) {
	jobs := r47Fetch(t, func(b string) Source { return &Greenhouse{BaseURL: b} }, r47Body(`{"jobs":[{"id":1,"title":"Accountant",
		"absolute_url":"https://job-boards.greenhouse.io/acme/jobs/1","location":{"name":"Istanbul, Turkey"},"content":"x",
		"metadata":[{"id":1,"name":"Employment Type","value":"Part-time","value_type":"single_select"},
		{"id":2,"name":"Job Type","value":"Corporate","value_type":"single_select"}]}]}`))
	if len(jobs) != 1 || jobs[0].EmploymentHint != model.EmploymentPartTime {
		t.Errorf("%+v", jobs)
	}
}

// The keys of "salary" are in recruitee_obilet.json (all null there); the values here are assumed.
func TestBughuntR47RecruiteeSalary(t *testing.T) {
	for _, v := range []string{`3000,"max":4500`, `"3000.0","max":"4500.0"`} {
		jobs := r47Fetch(t, func(b string) Source { return &Recruitee{BaseURLPattern: b + "/%s"} }, r47Body(`{"offers":[{"id":1,"title":"Accountant",
			"status":"published","careers_url":"https://acme.recruitee.com/o/accountant","city":"Berlin","country_code":"DE","location":"Berlin",
			"salary":{"min":`+v+`,"currency":"EUR","period":"month"}}]}`))
		if len(jobs) != 1 {
			t.Fatalf("%d jobs", len(jobs))
		}
		if !strings.Contains(jobs[0].SalaryText, "EUR") || !strings.Contains(jobs[0].SalaryText, "per month") {
			t.Errorf("pay lost: %q", jobs[0].SalaryText)
		}
	}
}
