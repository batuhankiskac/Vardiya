package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Round 64, reviewer B: "defaults" of a user's own source are "used when a field is
// missing or empty" (docs/SOURCES.md), not against what the posting says.
func TestR64BDefaultsAgainstStatedValue(t *testing.T) {
	const missing = ""
	for _, c := range []struct {
		name   string
		fields string
		remote model.Remote
		empl   model.EmploymentType
	}{
		{"either kind of work", `,"mode":"remote","type":"Full-time or part-time"`, model.RemoteRemote, model.EmploymentUnknown},
		{"remote: false", `,"mode":false,"type":"full time"`, model.RemoteUnknown, model.EmploymentFullTime},
		{"control: missing", missing, model.RemoteRemote, model.EmploymentFullTime},
		{"control: empty", `,"mode":"","type":""`, model.RemoteRemote, model.EmploymentFullTime},
		{"control: stated and known", `,"mode":"on-site","type":"part-time"`, model.RemoteOnsite, model.EmploymentPartTime},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `[{"title":"Nurse","link":"/1"%s}]`, c.fields)
			}))
			defer srv.Close()
			d := mustDef(t, `
id: demo
name: Demo
kind: json
request: {url: "`+srv.URL+`/api"}
fields: {title: title, url: link, remote: mode, employment: type}
defaults: {remote: remote, employment: full time}
`)
			res, err := (&Declarative{Def: d}).Fetch(context.Background(), http.DefaultClient, Request{Company: d.Company()})
			if err != nil || len(res.Jobs) != 1 {
				t.Fatalf("%v %+v", err, res)
			}
			j := res.Jobs[0]
			if j.RemoteHint != c.remote || j.EmploymentHint != c.empl {
				t.Errorf("remote = %q, employment = %q; want %q, %q", j.RemoteHint, j.EmploymentHint, c.remote, c.empl)
			}
		})
	}
}
