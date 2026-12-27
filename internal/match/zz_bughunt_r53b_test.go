// file: internal/match/zz_bughunt_r53b_test.go
package match

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
)

func r53bJob(title, desc string) model.Job {
	return model.Job{CanonicalKey: "r53b|" + title, Source: model.ATSLever, SourceID: title, URL: "https://x/" + title,
		Title: title, Company: "Co", CompanySlug: "co", City: "İstanbul", Country: "TR", LocationText: "İstanbul", Remote: model.RemoteOnsite,
		EmploymentType: model.EmploymentInternship, RoleCategory: "software", DescriptionText: desc,
		Postings: []model.Posting{{Source: model.ATSLever, SourceID: title, URL: "https://x/" + title}}}
}

// Postings without a text cannot be scored; they must not take the places of
// those that can ("score the best 2" scores 2).
func TestR53BTextlessTakesTheTopN(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		text string // of the two best titles
	}{
		{"control: all have a text", "Go ve PostgreSQL ile servis geliştirecek stajyer."},
		{"the best two have none", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			ids, _, err := e.st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{
				r53bJob("Go Backend Developer Intern", c.text), r53bJob("Backend Developer Intern (Go, PostgreSQL)", c.text),
				r53bJob("Yazılım Stajyeri", "Ekibimize yazılım stajyeri arıyoruz, temel Python bilgisi yeterli."),
				r53bJob("Teknoloji Stajyeri", "Teknoloji ekibimizde uzun dönem staj yapacak öğrenciler arıyoruz."),
			})
			if err != nil {
				t.Fatal(err)
			}
			res, err := e.eng.Execute(ctx, RunRequest{IDs: ids, Limit: 2})
			if err != nil {
				t.Fatal(err)
			}
			again, err := e.eng.Execute(ctx, RunRequest{IDs: ids, Limit: 2}) // the user presses "Match" again
			if err != nil {
				t.Fatal(err)
			}
			// Without the two that have no text, the first run has scored them all.
			if res.Ranked != 2 || res.Failed+again.Failed != 0 || c.text != "" && again.Ranked != 2 {
				t.Errorf("second run: scored %d, failed %d", again.Ranked, again.Failed)
				t.Errorf("scored %d of 2 (failed %d, prefiltered %d, provider calls %d)", res.Ranked, res.Failed, res.Prefiltered, e.prov.calls.Load())
			}
		})
	}
}

// Jobs the hard filters exclude must not hide suitable ones that are older.
func TestR53BUnscoredBehindExcludedJobs(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		newer int
	}{
		{"control: 10 newer jobs in another city", 10},
		{"a full page of newer jobs in another city", contract.MaxJobBatch},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			if _, before, err := UnscoredEligible(ctx, e.st, e.prof, now); err != nil || len(before) == 0 {
				t.Fatalf("setup: eligible %d, err %v", len(before), err)
			}
			var jobs []model.Job
			for i := range c.newer {
				j := r53bJob(fmt.Sprintf("Intern %d", i), strings.Repeat("Ofiste staj. ", 3))
				j.City, j.LocationText = "Ankara", "Ankara"
				jobs = append(jobs, j)
			}
			if _, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now.Add(-time.Hour)), jobs); err != nil {
				t.Fatal(err)
			}
			total, ids, err := UnscoredEligible(ctx, e.st, e.prof, now)
			if err != nil {
				t.Fatal(err)
			}
			if len(ids) == 0 {
				t.Errorf("%d unscored, none offered for scoring, although older suitable ones wait", total)
			}
		})
	}
}
