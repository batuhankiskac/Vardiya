// file: internal/autopilot/zz_bughunt_r54a_test.go
package autopilot

import (
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The provider goes down for an hour while a batch is read. Whether it had
// answered for one posting of that batch must not decide over the others.
func TestR54AOutageInsideABatchDropsPostings(t *testing.T) {
	for _, c := range []struct {
		name     string
		answered int // postings read before the outage
	}{
		{"control: down before the first answer", 0},
		{"down after the first answer", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10})
			for i := range 4 {
				e.seed("2026-12-16T06:00:00Z", mkJob(fmt.Sprintf("Go Intern %d", i), fmt.Sprintf("Co%d", i), "İstanbul", model.EmploymentInternship, "software", "Go ve PostgreSQL ile servis geliştirecek stajyer aranıyor."))
			}
			left := c.answered
			for i := range 4 * 120 { // four hours of ticks, down for the first one
				_, _ = e.run.Run(ctx, "tick")
				rows, err := e.st.DB().Query(`SELECT id FROM jobs WHERE extraction_status = 'queued' ORDER BY id`)
				if err != nil {
					t.Fatal(err)
				}
				var ids []int64
				for rows.Next() {
					var id int64
					_ = rows.Scan(&id)
					ids = append(ids, id)
				}
				rows.Close()
				for _, id := range ids {
					if i >= 120 || left > 0 {
						left--
						e.ext.complete(t, id)
					} else if err := e.st.SetExtractionProviderFailed(ctx, id, "connection refused", store.ProviderDown); err != nil {
						t.Fatal(err)
					}
				}
				e.clock = e.clock.Add(30 * time.Second)
			}
			for i := range 4 {
				if s := e.stage(fmt.Sprintf("Go Intern %d", i)); s != StageRanked {
					t.Errorf("posting %d ended as %q three hours after the outage, want %q", i, s, StageRanked)
				}
			}
		})
	}
}
