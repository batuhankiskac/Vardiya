package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r10bSR(t *testing.T, total, served int, gone string) *SmartRecruiters {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := strings.TrimPrefix(r.URL.Path, "/v1/companies/acme/postings/"); id != r.URL.Path {
			if id == gone {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"postingUrl":"https://example.com/%s"}`, id)
			return
		}
		var off int
		fmt.Sscan(r.URL.Query().Get("offset"), &off)
		var items []string
		for i := off; i < min(off+100, served); i++ {
			items = append(items, fmt.Sprintf(`{"id":"%d","name":"Job %d"}`, i, i))
		}
		fmt.Fprintf(w, `{"totalFound":%d,"content":[%s]}`, total, strings.Join(items, ","))
	}))
	t.Cleanup(srv.Close)
	return &SmartRecruiters{BaseURL: srv.URL}
}

// An empty second page of a 150-posting board is a partial listing.
func TestBughuntR10BSmartRecruitersEmptyPage(t *testing.T) {
	res, err := r10bSR(t, 150, 100, "").Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "acme"}})
	if err == nil && len(res.Jobs) < 150 {
		t.Errorf("%d of 150 postings returned without an error: the collector closes the rest", len(res.Jobs))
	}
}

// A posting taken down between the list and its detail request.
func TestBughuntR10BSmartRecruitersPostingGone(t *testing.T) {
	res, err := r10bSR(t, 3, 3, "1").Fetch(context.Background(), http.DefaultClient, Request{Company: model.Company{Board: "acme"}})
	if err != nil || len(res.Jobs) != 2 {
		t.Errorf("jobs = %d, err = %v; want the 2 postings that are still online", len(res.Jobs), err)
	}
}
