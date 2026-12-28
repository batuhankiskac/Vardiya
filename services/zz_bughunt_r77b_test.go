package services

import (
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 77, reviewer B. "Match" in the inbox takes the first 2,000 jobs of the list, the
// same ones at every press: with a longer list the others never get their fit, and the
// question names 2,000 jobs beside a list of more.
func TestR77BMatchReachesTheWholeList(t *testing.T) {
	for _, c := range []struct {
		name          string
		jobs, presses int
	}{
		{"2,300 jobs, pressed three times", 2300, 3},
		{"control: 300 jobs, pressed once", 300, 1},
		{"control: 2,000 jobs, pressed once", 2000, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			st := openWatchStore(t)
			prof, err := profile.Parse(docs.ExampleProfile)
			if err != nil {
				t.Fatal(err)
			}
			f := profileFileR7B(t)
			if _, err := f.Save(prof); err != nil {
				t.Fatal(err)
			}
			jobs := make([]model.Job, c.jobs)
			for i := range jobs {
				id := fmt.Sprintf("j%05d", i)
				jobs[i] = model.Job{CanonicalKey: "acme|" + id, Source: model.ATSLever, SourceID: id, URL: "https://x.example/" + id, Title: "Hemşire " + id,
					Company: "Acme", CompanySlug: "acme", Remote: model.RemoteUnknown, EmploymentType: model.EmploymentUnknown, DescriptionText: "Hasta bakımı", RoleCategory: "healthcare",
					Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x.example/" + id}}}
			}
			if _, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), jobs); err != nil {
				t.Fatal(err)
			}
			s := NewMatchService(match.NewEngine(st, nil, f.Load), st, f)
			counts := []int{}
			for range c.presses {
				n, err := s.StartFiltered(ctx, model.JobFilter{}, false)
				if err != nil {
					t.Fatal(err)
				}
				counts = append(counts, n)
				for i := 0; s.Progress().Active && i < 6000; i++ {
					time.Sleep(10 * time.Millisecond)
				}
			}
			var left int
			if err := st.DB().QueryRow(`SELECT COUNT(*) FROM jobs WHERE match_status = ''`).Scan(&left); err != nil {
				t.Fatal(err)
			}
			if left > 0 {
				t.Errorf("pressed %d times (%v jobs looked at): %d of %d jobs were never looked at", c.presses, counts, left, c.jobs)
			}
		})
	}
}
