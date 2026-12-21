package store

import (
	"testing"
	"time"
)

// ST-2: DeleteUnfinished removes pending and running rows of a kind.
// CompleteItem/FailItem then run UPDATE ... WHERE id = ? with no state guard
// and never check RowsAffected. Completing an item that no longer exists must
// be reported as an error, not silently succeed: a sibling worker that finishes
// after the cancel would otherwise write results for a run that was aborted.
func TestBughuntST2(t *testing.T) {
	s := openTest(t)
	ok, err := s.Enqueue(ctx, KindRerank, "job-1", `{"jobId":1}`, 0)
	if err != nil || !ok {
		t.Fatalf("enqueue: ok=%v err=%v", ok, err)
	}
	it, claimed, err := s.ClaimNextKind(ctx, time.Now(), KindRerank)
	if err != nil || !claimed {
		t.Fatalf("claim: claimed=%v err=%v", claimed, err)
	}
	// The match engine's fatal path cancels the whole kind while a sibling
	// worker is mid-rerank on this item.
	if err := s.DeleteUnfinished(ctx, KindRerank); err != nil {
		t.Fatal(err)
	}
	// The sibling worker finishes and reports the outcome. The row is gone;
	// both calls must report that instead of returning success.
	if err := s.CompleteItem(ctx, it.ID); err == nil {
		t.Error("CompleteItem on a deleted queue item returned nil error: silent no-op (UPDATE ... WHERE id=? with no state guard, RowsAffected unchecked)")
	}
	if _, err := s.FailItem(ctx, it, "rerank failed", time.Time{}); err == nil {
		t.Error("FailItem on a deleted queue item returned nil error: silent no-op (UPDATE ... WHERE id=? with no state guard, RowsAffected unchecked)")
	}
	// Sanity: the item is really gone, so a correct implementation had
	// every chance to notice.
	p, r, d, f, err := s.QueueCounts(ctx, KindRerank)
	if err != nil || p+r+d+f != 0 {
		t.Fatalf("queue should be empty after DeleteUnfinished: pending=%d running=%d done=%d failed=%d err=%v", p, r, d, f, err)
	}
}
