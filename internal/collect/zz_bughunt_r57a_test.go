package collect

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A board that writes 0 and 0 may still say the pay in the next mapped field.
func TestR57APayTextBesideTwoZeros(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }))
	defer srv.Close()
	for _, c := range []struct{ pay, want string }{
		{`"min":30000,"max":40000,"text":""`, "30000 - 40000"},            // control
		{`"min":0,"max":0,"text":""`, ""},                                 // control
		{`"min":null,"max":null,"text":"30.000 TL net"`, "30.000 TL net"}, // control
		{`"min":0,"max":0,"text":"30.000 TL net"`, "30.000 TL net"},
	} {
		body = `[{"title":"Cook","url":"https://x.example/1",` + c.pay + `}]`
		d, err := sources.ParseDef([]byte("id: my-source\nname: My\nkind: json\nrequest: {url: '" + srv.URL + "'}\nfields: {title: title, url: url, salary: [min, max, text]}\n"))
		if err != nil {
			t.Fatal(err)
		}
		res, err := (&sources.Declarative{Def: d}).Fetch(context.Background(), http.DefaultClient, sources.Request{Company: d.Company()})
		if err != nil {
			t.Fatal(err)
		}
		j := Normalize(d.Company(), res.Jobs[0])
		t.Logf("%s: %q %v", c.pay, j.SalaryText, j.SalaryMin != nil)
		if j.SalaryText != c.want {
			t.Errorf("%s: pay %q, want %q", c.pay, j.SalaryText, c.want)
		}
	}
}
