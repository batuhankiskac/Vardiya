package youthall

import (
	"context"
	"fmt"
	"testing"
)

// YH-3 holds for the first run only: the next one is green again although no
// page has ever been read.
func TestBughuntR16ASecondRunWithoutDataIsGreen(t *testing.T) {
	site, c := r15crawler(t)
	for i := range 20 {
		p := fmt.Sprintf("/tr/ornek/staj_%d/", i)
		site.jobs[p], site.pages[p] = "2026-12-12T22:24:28+03:00", r14Maintenance
	}
	for run := 1; run <= 2; run++ {
		res, err := c.Run(context.Background())
		if err == nil && res.LastError == "" {
			t.Errorf("run %d: %d of 20 pages carried no job data, reported as clean", run, res.Fetched)
		}
	}
}
