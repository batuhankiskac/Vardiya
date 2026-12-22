package pipeline

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

type r12bPage string

func (p r12bPage) Do(r *http.Request) (*http.Response, error) {
	code, body := 200, string(p)
	if r.URL.Path == "/robots.txt" {
		code, body = 404, ""
	}
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// Adding a link again whose job was merged away must lead to the kept job:
// what the user does on the merged copy shows up nowhere.
func TestBughuntR12BAddAgainAfterMerge(t *testing.T) {
	ctx := context.Background()
	p, st := setup(t, &fakeLLM{})
	f := webfetch.New(r12bPage(`<h1>Cook</h1><main><p>` + strings.Repeat("Our kitchen is looking for a cook. ", 5) + `</p></main>`))
	const link = "https://jobs.example.com/cook"
	first, err := p.AddByURL(ctx, f, link)
	if err != nil {
		t.Fatal(err)
	}
	kept := addJob(t, st, "1", "Cook (m/f)")
	if err := st.MergeJobs(ctx, first.JobID, kept, "2026-12-10T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	again, err := p.AddByURL(ctx, f, link)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, again.JobID, model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if l, _ := st.ListTracked(ctx); len(l) != 1 {
		t.Errorf("job %d opened (the kept job is %d); saved, but the tracker shows %d jobs", again.JobID, kept, len(l))
	}
}
