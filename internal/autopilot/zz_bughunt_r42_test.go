package autopilot

import (
	"math/rand"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// An application made three weeks ago is moved to "interview" by mistake and
// put back: the digest must not report a new application this week.
func TestH42DigestUndoIsNotANewApplication(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	ids, _, err := st.UpsertJobs(ctx, model.FormatTime(now.Add(-30*24*time.Hour)), []model.Job{
		mkJob("Go Intern", "Acme", "İstanbul", model.EmploymentInternship, "software", "d"),
		mkJob("QA Intern", "Beta", "İstanbul", model.EmploymentInternship, "software", "d"),
	})
	if err != nil {
		t.Fatal(err)
	}
	set := func(id int64, s model.UserState) {
		if err := st.SetUserState(ctx, id, s); err != nil {
			t.Fatal(err)
		}
	}
	set(ids[0], model.StateApplied)
	set(ids[1], model.StateApplied)
	if _, err := st.DB().Exec(`UPDATE job_state_history SET at = ?`, model.FormatTime(now.Add(-21*24*time.Hour))); err != nil {
		t.Fatal(err)
	}
	// wrong click, undone
	set(ids[0], model.StateInterview)
	set(ids[0], model.StateApplied)
	// this week: a wrong "applied" click on a saved job, undone
	set(ids[1], model.StateRejected)
	set(ids[1], model.StateApplied)
	d, err := BuildDigest(ctx, st, 60, time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Applied) != 0 || d.Summary.Applied != 0 {
		t.Errorf("applied list = %d, summary.applied = %d; want 0, 0", len(d.Applied), d.Summary.Applied)
	}
	if len(d.Responses) != 0 || d.Summary.Responses != 0 || d.Summary.Interviews != 0 {
		t.Errorf("responses = %+v summary = %+v; want none", d.Responses, d.Summary)
	}
}

func TestH42DigestUndoneApplyStaysInList(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ids, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), []model.Job{mkJob("Go Intern", "Acme", "İstanbul", model.EmploymentInternship, "software", "d")})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []model.UserState{model.StateSaved, model.StateApplied, model.StateSaved} {
		if err := st.SetUserState(ctx, ids[0], s); err != nil {
			t.Fatal(err)
		}
	}
	d, err := BuildDigest(ctx, st, 60, time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Applied) != d.Summary.Applied {
		t.Errorf("applied list has %d entries, summary says %d\n%s", len(d.Applied), d.Summary.Applied, d.Markdown())
	}
}

// Model: random clicks; the list and the count of applications must agree.
func TestH42DigestModel(t *testing.T) {
	for seed := int64(0); seed < 50; seed++ {
		r := rand.New(rand.NewSource(seed))
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		ids, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), []model.Job{mkJob("Go Intern", "Acme", "İstanbul", model.EmploymentInternship, "software", "d")})
		if err != nil {
			t.Fatal(err)
		}
		states := []model.UserState{model.StateNew, model.StateSaved, model.StateApplied, model.StateInterview, model.StateRejected}
		var ops []model.UserState
		for i := 0; i < 4; i++ {
			s := states[r.Intn(len(states))]
			ops = append(ops, s)
			if err := st.SetUserState(ctx, ids[0], s); err != nil {
				t.Fatal(err)
			}
			d, err := BuildDigest(ctx, st, 60, time.Now().Add(time.Second))
			if err != nil {
				t.Fatal(err)
			}
			if len(d.Applied) > d.Summary.Applied {
				t.Errorf("seed %d ops %v: list %d, count %d", seed, ops, len(d.Applied), d.Summary.Applied)
				st.Close()
				return
			}
		}
		st.Close()
	}
}
