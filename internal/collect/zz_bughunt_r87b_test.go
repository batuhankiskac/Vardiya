package collect

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

type r87bDoer func(*http.Request) (int, string)

func (d r87bDoer) Do(r *http.Request) (*http.Response, error) {
	code, body := d(r)
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// SmartRecruiters answers 200 with an empty list for a company that does not
// exist (see smartrecruiters.go), so the test of a mistyped name must not say
// that the board exists.
func TestBughuntR87BUnknownBoard(t *testing.T) {
	c := New(nil, sources.DefaultRegistry(), Options{Client: r87bDoer(func(r *http.Request) (int, string) {
		switch {
		case !strings.Contains(r.URL.Host, "smartrecruiters"):
			return 404, `{}`
		case strings.HasSuffix(r.URL.Path, "/companies/Acme/postings"):
			return 200, `{"offset":0,"limit":100,"totalFound":1,"content":[{"id":"1","name":"Nurse","location":{"city":"Izmir","country":"tr"}}]}`
		case strings.HasSuffix(r.URL.Path, "/postings/1"):
			return 200, `{"postingUrl":"https://jobs.smartrecruiters.com/Acme/1","jobAd":{"sections":{"jobDescription":{"title":"Job","text":"Night shifts"}}}}`
		}
		return 200, `{"offset":0,"limit":100,"totalFound":0,"content":[]}`
	})})
	probe := func(ats model.ATS, board string) (int, error) {
		r, err := c.Probe(t.Context(), model.Company{Slug: "u-x", Name: board, ATS: ats, Board: board})
		return r.Jobs, err
	}
	if n, err := probe(model.ATSSmartRecruiters, "Acme"); n != 1 || err != nil { // control
		t.Fatalf("real board: %d %v", n, err)
	}
	if _, err := probe(model.ATSGreenhouse, "acmee"); err == nil { // control
		t.Error("an unknown Greenhouse board passed")
	}
	// The dialog tells this apart from a board that works: see round87b.spec.ts.
	if n, err := probe(model.ATSSmartRecruiters, "Acmee"); n != 0 || err != nil {
		t.Errorf("unknown company: %d %v", n, err)
	}
}
