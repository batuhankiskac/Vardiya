// file: internal/sources/zz_bughunt_r49c_test.go
package sources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r49Serve(t *testing.T, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	t.Cleanup(srv.Close)
	return srv
}

// RemoteOK sends its descriptions encoded twice: the capture holds the letters
// U+00E2 U+0080 U+0093 where the posting has a dash.
func TestR49RemoteOKDoubleEncoding(t *testing.T) {
	b, err := os.ReadFile("testdata/remoteok_api.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := r49Serve(t, b)
	res, err := (&RemoteOK{BaseURL: srv.URL}).Fetch(context.Background(), srv.Client(), Request{})
	if err != nil || len(res.Jobs) != 4 {
		t.Fatalf("%d jobs, %v", len(res.Jobs), err)
	}
	for _, j := range res.Jobs {
		for _, bad := range []string{"\u00e2\u0080", "\u00c2\u00a0"} {
			if i := strings.Index(j.DescriptionHTML, bad); i >= 0 {
				t.Errorf("%q: %d times %q, first in %.60q", j.Title, strings.Count(j.DescriptionHTML, bad), bad, j.DescriptionHTML[i:])
			}
		}
	}

	// Control: text that is encoded once must stay as it is.
	const good = "Café – Müşteri “Danışmanı” Ânkara 5 £"
	one, _ := json.Marshal([]map[string]any{{"id": "1", "position": good, "url": "https://x/1", "description": good}})
	srv = r49Serve(t, one)
	res, err = (&RemoteOK{BaseURL: srv.URL}).Fetch(context.Background(), srv.Client(), Request{})
	if err != nil || len(res.Jobs) != 1 || res.Jobs[0].DescriptionHTML != good || res.Jobs[0].Title != good {
		t.Errorf("control: %+v %v", res.Jobs, err)
	}
}

// The capture has an expiryDate for every posting (Unix seconds).
func TestR49HimalayasExpiryDate(t *testing.T) {
	b, err := os.ReadFile("testdata/himalayas_search.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Jobs []struct {
			GUID       string `json:"guid"`
			PubDate    int64  `json:"pubDate"`
			ExpiryDate int64  `json:"expiryDate"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(b, &raw); err != nil || len(raw.Jobs) == 0 {
		t.Fatal(err)
	}
	srv := r49Serve(t, b)
	res, err := (&Himalayas{BaseURL: srv.URL}).Fetch(context.Background(), srv.Client(), Request{})
	if err != nil || len(res.Jobs) != len(raw.Jobs) {
		t.Fatalf("%d jobs, %v", len(res.Jobs), err)
	}
	for i, j := range res.Jobs {
		if want := timeFromEpoch(raw.Jobs[i].PubDate); j.PostedAt != want { // control
			t.Errorf("%s: posted %q, want %q", j.Title, j.PostedAt, want)
		}
		if want := timeFromEpoch(raw.Jobs[i].ExpiryDate); j.DeadlineAt != want {
			t.Errorf("%s: deadline %q, the board says %q", j.Title, j.DeadlineAt, want)
		}
	}
}

// SR-13 for the one board whose answer is a bare array.
func TestR49NullIsNoEmptyBoard(t *testing.T) {
	null, empty := r49Serve(t, []byte("null")), r49Serve(t, []byte("[]"))
	req := Request{Company: model.Company{Board: "b"}}
	for name, src := range map[string]Source{
		"lever":      &Lever{BaseURL: null.URL},
		"greenhouse": &Greenhouse{BaseURL: null.URL}, // controls
		"ashby":      &Ashby{BaseURL: null.URL},
		"workable":   &Workable{BaseURL: null.URL},
		"recruitee":  &Recruitee{BaseURLPattern: null.URL + "/%s"},
	} {
		if res, err := src.Fetch(context.Background(), null.Client(), req); err == nil {
			t.Errorf("%s: null is a good fetch of %d jobs; every stored job would be closed", name, len(res.Jobs))
		}
	}
	if _, err := (&Lever{BaseURL: empty.URL}).Fetch(context.Background(), empty.Client(), req); err != nil {
		t.Errorf("control: an empty board is no error: %v", err)
	}
}
