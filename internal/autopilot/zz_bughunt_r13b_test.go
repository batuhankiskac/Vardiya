package autopilot

import (
	"strings"
	"testing"
)

// The user merges a duplicate while the autopilot works on both copies.
func TestBughuntR13BMergedCopyAnnounced(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	e.seed("2026-12-16T06:30:00Z", standardJobs()[:2]...)
	e.mustRun("fetch")
	kept, dup := e.ids["Backend Developer Intern"], e.ids["Go Engineer Intern"]
	if err := e.st.MergeJobs(ctx, dup, kept, "2026-12-16T06:40:00Z"); err != nil {
		t.Fatal(err)
	}
	e.ext.complete(t, kept, dup)
	rep := e.mustRun("tick")
	if rep.RerankCalls != 1 {
		t.Errorf("rerank calls = %d, want 1: one was spent on the hidden copy", rep.RerankCalls)
	}
	if len(e.sent) != 1 || strings.Contains(e.sent[0], "Go Engineer Intern") {
		t.Errorf("the merged copy is announced as another job: %q", e.sent)
	}
}
