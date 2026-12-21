package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// When every detail page answers 404 the endpoint changed; an empty result
// would close all jobs of the board.
func TestBughuntR12DSmartRecruitersNoDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/postings") {
			_, _ = w.Write([]byte(`{"totalFound":2,"content":[{"id":"1","name":"A"},{"id":"2","name":"B"}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	s := &SmartRecruiters{BaseURL: srv.URL}
	if _, err := s.Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "x"}}); err == nil {
		t.Fatal("a board without any readable posting counted as a good fetch")
	}
}
