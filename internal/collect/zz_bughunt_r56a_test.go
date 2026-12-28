package collect

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/sources"
)

// "max": 0 is how many boards say that there is no upper end.
func TestR56ADeclaredPayWithoutAnUpperEnd(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }))
	defer srv.Close()
	for _, c := range []struct {
		pay    string
		lo, hi float64
	}{
		{`"min":50000,"max":70000`, 50000, 70000}, // control
		{`"min":50000,"max":null`, 50000, 50000},  // control
		{`"min":0,"max":70000`, 70000, 70000},     // control
		{`"min":50000,"max":0`, 50000, 50000},
		{`"min":"1,250,000","max":"1,500,000"`, 1250000, 1500000},
	} {
		body = `[{"title":"Cook","url":"https://x.example/1","cur":"TRY",` + c.pay + `}]`
		d, err := sources.ParseDef([]byte("id: my-source\nname: My\nkind: json\nrequest: {url: '" + srv.URL + "'}\nfields: {title: title, url: url, salary: [min, max, cur]}\n"))
		if err != nil {
			t.Fatal(err)
		}
		res, err := (&sources.Declarative{Def: d}).Fetch(context.Background(), http.DefaultClient, sources.Request{Company: d.Company()})
		if err != nil {
			t.Fatal(err)
		}
		j := Normalize(d.Company(), res.Jobs[0])
		if j.SalaryMin == nil || *j.SalaryMin != c.lo || *j.SalaryMax != c.hi {
			lo, hi := 0.0, 0.0
			if j.SalaryMin != nil {
				lo, hi = *j.SalaryMin, *j.SalaryMax
			}
			t.Errorf("%s = %.0f-%.0f, want %.0f-%.0f (text %q)", c.pay, lo, hi, c.lo, c.hi, j.SalaryText)
		}
	}
}
