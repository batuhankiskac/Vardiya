package sources_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/salary"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// Lever may send one end of a pay range only.
func TestBughuntR27ALeverOneEnd(t *testing.T) {
	for _, c := range []struct {
		rng  string
		want string
		min  float64
	}{
		{`{"min":50000,"currency":"USD","interval":"per-year-salary"}`, "50000 USD per year", 50000},
		{`{"max":60000,"currency":"USD","interval":"per-year-salary"}`, "max. 60000 USD per year", 0},
		{`{"min":50000,"max":60000,"currency":"USD","interval":"per-year-salary"}`, "50000–60000 USD per year", 50000},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`[{"id":"1","text":"Cook","hostedUrl":"https://jobs.lever.co/x/1","salaryRange":` + c.rng + `}]`))
		}))
		res, err := (&sources.Lever{BaseURL: srv.URL}).Fetch(t.Context(), srv.Client(), sources.Request{Company: model.Company{Board: "x"}})
		srv.Close()
		if err != nil || len(res.Jobs) != 1 {
			t.Fatal(err, res)
		}
		got := res.Jobs[0].SalaryText
		if r, _ := salary.Parse(got); got != c.want || r.Min != c.min {
			t.Errorf("%q, parsed %+v", got, r)
		}
	}
}
