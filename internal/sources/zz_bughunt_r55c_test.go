// file: internal/sources/zz_bughunt_r55c_test.go
package sources

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The "Category pages" field of SecretCV takes free text. A line the adapter
// cannot use must not end as a good fetch without postings.
func TestR55CSecretCVUnusableCategoryPages(t *testing.T) {
	asked := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		io.WriteString(w, `<div class="cv-job-box"><a data-job-detail-link href="/ornek/hemsire-is-ilanlari-1">Hemşire</a><a class="company">Örnek</a></div>`)
	}))
	defer s.Close()
	run := func(queries ...string) (Result, error) {
		asked = 0
		return (&SecretCV{BaseURL: s.URL, SiteURL: s.URL, DetailLimit: 1}).Fetch(context.Background(), http.DefaultClient,
			Request{Company: model.Company{Slug: "secretcv", ATS: model.ATSSecretCV, Queries: queries}})
	}
	for _, q := range [][]string{nil, {"is-ilanlari/staj-is-ilanlari"}} {
		if r, err := run(q...); err != nil || len(r.Jobs) != 1 {
			t.Fatalf("control: %v = %d jobs, %v", q, len(r.Jobs), err)
		}
	}
	for _, q := range []string{"https://www.secretcv.com/is-ilanlari/staj-is-ilanlari", "hemşire", "staj-is-ilanlari"} {
		if r, err := run(q); err == nil && len(r.Jobs) == 0 {
			t.Errorf("%q: success with 0 postings after %d requests; the source looks healthy and finds nothing any more", q, asked)
		}
	}
}
