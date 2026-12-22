package sources

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR11BHNTitleCut(t *testing.T) {
	for _, pad := range []string{"", "x"} {
		c := hnItem{ID: 1, Text: "Müller GmbH | " + pad + "Software Engineer für verteilte Systeme und Datenbanken (Go, Rust) | Backend Developer für Zahlungssysteme mit höchster Verfügbarkeit | Frontend Engineer für äöüäöüäöüäöüäöüäöüäöü | Berlin, Germany | Remote"}
		rj, ok := ParseHNComment(c)
		if !ok {
			t.Fatal("setup")
		}
		if !strings.HasSuffix(rj.Title, "…") {
			t.Fatalf("setup: not cut: %q", rj.Title)
		}
		if !utf8.ValidString(rj.Title) {
			t.Errorf("title is not valid UTF-8: %q", rj.Title)
		}
	}
}

// A 200 answer without the list of postings is an error, not an empty list.
func TestBughuntR11BFeedAnswerWithoutList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"success":false,"message":"temporarily unavailable","data":null}`))
	}))
	defer srv.Close()
	for _, s := range []Source{
		&Kariyer{BaseURL: srv.URL, SiteURL: "https://www.kariyer.net", PageSize: 25, DetailLimit: 5},
		&Remotive{BaseURL: srv.URL},
		&Himalayas{BaseURL: srv.URL, MaxPages: 1},
		&Arbeitnow{BaseURL: srv.URL, MaxPages: 1},
	} {
		res, err := s.Fetch(t.Context(), http.DefaultClient, Request{Company: model.Company{Slug: string(s.ATS()), ATS: s.ATS()}})
		if err == nil {
			t.Errorf("%s: an error answer is recorded as a successful fetch with %d jobs", s.ATS(), len(res.Jobs))
		}
	}
}
