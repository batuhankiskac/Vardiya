// file: internal/qualityscan/zz_bughunt_r49b_test.go
package qualityscan

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A public recruitment runs for three months: the posting names a deadline
// that has not passed and its board listed it an hour ago.
func TestR49StaleBeforeDeadline(t *testing.T) {
	ctx := context.Background()
	s := faz6cOpen(t)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	add := func(title, posted, deadline string) int64 {
		j := faz6cJob("Ankara Şehir Hastanesi", title, "Ankara", title)
		j.PostedAt, j.DeadlineAt = posted, deadline
		ids, _, err := s.UpsertJobs(ctx, "2026-12-27T11:00:00Z", []model.Job{j})
		if err != nil {
			t.Fatal(err)
		}
		return ids[0]
	}
	const old = "2026-10-20T08:00:00Z" // 68 days ago
	for _, c := range []struct {
		title, posted, deadline string
		closed                  bool
	}{
		{"Hemşire", old, "2027-01-15T23:59:59Z", false},
		{"Ebe", old, "", true},                                            // control: old, no deadline known
		{"Laborant", old, "2026-12-01T23:59:59Z", true},                   // control: deadline passed
		{"Eczacı", "2026-12-20T08:00:00Z", "2027-01-15T23:59:59Z", false}, // control: recent
	} {
		id := add(c.title, c.posted, c.deadline)
		if _, err := Run(ctx, s, now); err != nil {
			t.Fatal(err)
		}
		j, err := s.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if j.Closed != c.closed {
			t.Errorf("%s, posted %s, deadline %q: closed %v, want %v", c.title, c.posted, c.deadline, j.Closed, c.closed)
		}
	}
}
