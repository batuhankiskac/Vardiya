package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/tracker"
)

func r43Store(t *testing.T) (*store.Store, int64) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ids, _, err := st.UpsertJobs(context.Background(), "2026-12-01T09:00:00Z", []model.Job{{CanonicalKey: "acme|nurse", Source: model.ATSLever,
		SourceID: "1", URL: "https://x/1", Title: "Nurse", Company: "Acme", CompanySlug: "acme"}})
	if err != nil {
		t.Fatal(err)
	}
	return st, ids[0]
}

func TestR43UndoneAnswerKeepsAppliedAt(t *testing.T) {
	ctx := context.Background()
	st, id := r43Store(t)
	for _, h := range [][3]string{{"new", "applied", "2026-12-05T09:00:00Z"}, {"applied", "rejected", "2026-12-14T09:00:00Z"}, {"rejected", "applied", "2026-12-14T09:01:00Z"}} {
		if _, err := st.DB().Exec(`INSERT INTO job_state_history(job_id, from_state, to_state, at) VALUES (?,?,?,?)`, id, h[0], h[1], h[2]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET user_state = 'applied' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	jobs, err := st.ListTracked(ctx)
	if err != nil || len(jobs) != 1 {
		t.Fatal(jobs, err)
	}
	if jobs[0].AppliedAt != "2026-12-05T09:00:00Z" {
		t.Errorf("ListTracked: applied at %s, want 5 December", jobs[0].AppliedAt)
	}
	if n := tracker.FollowUpNotices(jobs, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)); len(n) != 1 || n[0].Days != 15 {
		t.Errorf("15 days after applying: notices %+v, want one that says 15 days", n)
	}
	targets, err := st.ListResponseTargets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := emailimport.TargetsFor(emailimport.Message{Date: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}, targets); len(got) != 1 {
		t.Errorf("a mail sent 5 days after applying is taken as older than the application")
	}
}

func TestR43InterruptedReadingKeepsItsRetries(t *testing.T) {
	ctx := context.Background()
	st, _ := r43Store(t)
	if _, err := st.Enqueue(ctx, store.KindExtract, "extract:1", "{}", 0); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for range 2 {
		if _, ok, err := st.ClaimNext(ctx, now); !ok || err != nil {
			t.Fatal(ok, err)
		}
		if _, err := st.ResetRunning(ctx); err != nil {
			t.Fatal(err)
		}
	}
	it, ok, err := st.ClaimNext(ctx, now)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	if final, err := st.FailItem(ctx, it, "timeout", now.Add(time.Minute)); err != nil || final {
		t.Errorf("first error of the posting is final (attempt %d of %d), err %v", it.Attempts, it.MaxAttempts, err)
	}
}

func TestR43UnhideGivesTheStateBack(t *testing.T) {
	ctx := context.Background()
	st, id := r43Store(t)
	for _, s := range []model.UserState{model.StateApplied, model.StateHidden} {
		if err := st.SetUserState(ctx, id, s); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // the second call finds nothing to do
		if s, err := st.Unhide(ctx, id); err != nil || s != model.StateApplied {
			t.Fatalf("state %q, %v", s, err)
		}
	}
	if h, _ := st.StateHistory(ctx, id); len(h) != 1 {
		t.Errorf("history %+v, want the application only", h)
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET user_state = 'hidden' WHERE id = ?`, id); err != nil { // no trace of the hiding
		t.Fatal(err)
	}
	if s, err := st.Unhide(ctx, id); err != nil || s != model.StateNew {
		t.Errorf("without a hiding in the history: %q, %v", s, err)
	}
	if _, err := st.Unhide(ctx, 999); err == nil {
		t.Error("an unknown job was shown")
	}
}
