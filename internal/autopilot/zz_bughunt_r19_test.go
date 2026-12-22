package autopilot

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Postings waiting for the daily extraction budget must not be loaded, text
// and all, on every 30 s tick.
func TestBughuntR19AutopilotIdleTick(t *testing.T) {
	e := newEnv(t)
	e.enable(Settings{Enabled: true, MaxExtractPerDay: 1, MaxRerankPerDay: 1, RerankTopK: 1})
	var js []model.Job
	for i := range 3000 {
		js = append(js, mkJob(fmt.Sprintf("Go Backend Engineer Intern %d", i), "Acme", "istanbul", model.EmploymentInternship, "software", "Go "+strings.Repeat("lorem ipsum dolor sit ", 230)))
	}
	e.seed(model.FormatTime(e.now()), js...)
	for range 7 {
		e.mustRun("tick") // 500 are discovered per run
	}
	r := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			e.mustRun("tick")
		}
	})
	n, _ := e.run.idsAt(ctx, StageCandidate)
	t.Logf("%d waiting: idle tick %v, %d MB", len(n), time.Duration(r.NsPerOp()), r.AllocedBytesPerOp()>>20)
	if r.AllocedBytesPerOp() > 8<<20 {
		t.Fatalf("an idle tick reads %d MB for %d waiting postings", r.AllocedBytesPerOp()>>20, len(n))
	}
}
