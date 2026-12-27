// file: internal/collect/zz_bughunt_r49c_test.go
package collect

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The country filter of a source: a posting whose place is not known may be in
// the wanted country.
func TestR49CountryFilterKeepsUnknown(t *testing.T) {
	for loc, want := range map[string]bool{
		"": true, "Remote": true,
		"Istanbul, Turkey": true, "London": false, "Remote - Germany": false, // controls
	} {
		co := model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "b", Countries: []string{"TR"}}
		c, st := setup(t, &fakeSource{boards: map[string][]sources.RawJob{"b": {raw("1", "Accountant", loc)}}}, []model.Company{co}, nil)
		if _, err := c.FetchCompanies(context.Background(), "acme"); err != nil {
			t.Fatal(err)
		}
		if s, err := st.Stats(context.Background()); err != nil || (s.Open == 1) != want {
			t.Errorf("%q: open jobs = %d, kept should be %v (%v)", loc, s.Open, want, err)
		}
	}
}

// One answer "null" of Lever must not close the jobs of the board.
func TestR49LeverNullClosesNothing(t *testing.T) {
	const list = `[{"id":"1","text":"Accountant","hostedUrl":"https://jobs.lever.co/b/1"},{"id":"2","text":"Nurse","hostedUrl":"https://jobs.lever.co/b/2"}]`
	for _, tc := range []struct {
		second string
		open   int
	}{{"null", 2}, {`{"ok":false}`, 2}, {list, 2}, {"[]", 0}} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) == 1 {
				_, _ = w.Write([]byte(list))
			} else {
				_, _ = w.Write([]byte(tc.second))
			}
		}))
		st, err := store.Open(filepath.Join(t.TempDir(), "c.db"))
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: "b", Name: "B", ATS: model.ATSLever, Board: "b"}}); err != nil {
			t.Fatal(err)
		}
		c := New(st, sources.Registry{model.ATSLever: &sources.Lever{BaseURL: srv.URL}}, Options{AllowNonPublic: true, MinInterval: time.Millisecond})
		for range 2 {
			if _, err := c.FetchCompanies(ctx, "b"); err != nil {
				t.Fatal(err)
			}
		}
		if s, err := st.Stats(ctx); err != nil || s.Open != tc.open {
			t.Errorf("second answer %.12s: %d open jobs, want %d (%v)", tc.second, s.Open, tc.open, err)
		}
		st.Close()
		srv.Close()
	}
}
