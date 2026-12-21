package interview

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

type r9cSlow struct {
	started, release chan struct{}
}

func (s *r9cSlow) Run(ctx context.Context, _ llm.Task, _ llm.Request) (llm.Response, error) {
	close(s.started)
	<-s.release
	return llm.Response{}, context.Canceled
}

// Generating the questions of one job must not hold back the answers the user
// types for another job.
func TestBughuntR9CAnswerWaitsForOtherJob(t *testing.T) {
	f := &fakeRunner{}
	e, id, prof := newEngine(t, f)
	ctx := context.Background()
	if err := e.save(ctx, id, doc{Questions: []Question{{ID: "q1", Kind: KindCompany, Text: "?"}}}, profile.MatchVersion(prof)); err != nil {
		t.Fatal(err)
	}
	j, err := e.Store.GetJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	j.SourceID, j.CanonicalKey, j.Postings, j.URL = "other", "other", nil, "https://example.com/other"
	ids, _, err := e.Store.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{j})
	if err != nil || ids[0] == id {
		t.Fatal(ids, err)
	}
	slow := &r9cSlow{started: make(chan struct{}), release: make(chan struct{})}
	e.LLM = slow
	gen := make(chan struct{})
	go func() { defer close(gen); _, _ = e.Generate(ctx, ids[0], false, "tr") }()
	<-slow.started
	saved := make(chan error, 1)
	go func() { _, err := e.SaveAnswer(ctx, id, "q1", "my answer"); saved <- err }()
	select {
	case err := <-saved:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("answer of job A is not saved while the questions of job B are being generated")
	}
	close(slow.release)
	<-gen
}
