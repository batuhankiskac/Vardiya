package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// ST-40: a job mistakenly marked "applied" and later reverted (e.g. back to
// preparing) must not stay in the week's application count. WeeklySummary now
// counts an application only while it still stands (current state is applied
// or later). The job_state_history rows are kept and the funnel/insights
// "ever applied" read over history is deliberately unchanged.
func TestBughuntST40(t *testing.T) {
	s := openTest(t)
	since := "2000-01-01T00:00:00Z"
	set := func(id int64, st model.UserState) {
		t.Helper()
		if err := s.SetUserState(ctx, id, st); err != nil {
			t.Fatal(err)
		}
	}

	// a: applied then reverted to preparing — must NOT count.
	a := trackerJob(t, s, "ST40A", "")
	set(a, model.StateApplied)
	set(a, model.StatePreparing)

	// b: applied and still applied — counts.
	b := trackerJob(t, s, "ST40B", "")
	set(b, model.StateApplied)

	// c: applied -> interview — application stands; counts as applied,
	// interview and response.
	c := trackerJob(t, s, "ST40C", "")
	set(c, model.StateApplied)
	set(c, model.StateInterview)

	// d: applied -> rejected — a rejection is a response, not a revert; the
	// application still counts.
	d := trackerJob(t, s, "ST40D", "")
	set(d, model.StateApplied)
	set(d, model.StateRejected)

	// e: applied -> saved (revert) -> applied again — counts exactly once.
	e := trackerJob(t, s, "ST40E", "")
	set(e, model.StateApplied)
	set(e, model.StateSaved)
	set(e, model.StateApplied)

	// f: applied -> hidden — revert off the board; must NOT count.
	f := trackerJob(t, s, "ST40F", "")
	set(f, model.StateApplied)
	set(f, model.StateHidden)

	w, err := s.WeeklySummary(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	if w.Applied != 4 || w.Interviews != 1 || w.Responses != 2 || w.Offers != 0 {
		t.Fatalf("summary = %+v, want applied=4 interviews=1 responses=2 offers=0", w)
	}

	// The revert must not erase history: a's rows are still there.
	h, err := s.StateHistory(ctx, a)
	if err != nil || len(h) != 2 || h[0].To != "applied" || h[1].To != "preparing" {
		t.Fatalf("history of reverted job = %+v, %v", h, err)
	}

	// The funnel's "ever applied" view over job_state_history is unchanged:
	// the reverted job still shows applied among the states it reached.
	jobs, err := s.FunnelJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	EverApplied := map[int64]bool{}
	for _, j := range jobs {
		for _, st := range j.HistoryStates {
			if st == "applied" {
				EverApplied[j.ID] = true
			}
		}
	}
	if !EverApplied[a] || !EverApplied[f] {
		t.Fatalf("funnel lost ever-applied for reverted jobs: %+v", EverApplied)
	}
	if !EverApplied[b] || !EverApplied[c] || !EverApplied[d] || !EverApplied[e] {
		t.Fatalf("funnel lost ever-applied for standing applications: %+v", EverApplied)
	}

	// Window still respected.
	if w, _ = s.WeeklySummary(ctx, "2999-01-01T00:00:00Z"); w.Applied != 0 {
		t.Fatalf("future since: %+v", w)
	}
}
