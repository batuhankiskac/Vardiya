// Command matchcheck is the live check of the v0.3 matching pipeline on a
// COPY of the app database (never the app's own):
//
//	cp ~/Library/Application\ Support/Vardiya/vardiya.db* /tmp/mc/
//	go run ./cmd/matchcheck -db /tmp/mc/vardiya.db -pre 300 -ids 339,65,342,1578,340 -max-calls 6
//
// -pre runs only the free stages (hard filters + local prefilter) over the
// first N open internship/new-grad jobs and prints the top of the ranking.
// -ids reranks exactly those jobs with the LLM (route "bulk"), counting every
// provider call and refusing to exceed -max-calls. The profile is the
// fictional example in docs/.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/startup"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type capped struct {
	llm.Provider
	calls *atomic.Int32
	max   int32
}

func (c capped) Complete(ctx context.Context, r llm.Request) (llm.Response, error) {
	if n := c.calls.Add(1); n > c.max {
		return llm.Response{}, llm.Permanent(fmt.Errorf("live call cap %d reached", c.max))
	}
	return c.Provider.Complete(ctx, r)
}

func main() {
	dbPath := flag.String("db", "", "COPY of the database (required)")
	ids := flag.String("ids", "", "comma separated job ids to rerank with the LLM")
	pre := flag.Int("pre", 0, "free stages only over the first N open internship/new_grad jobs")
	maxCalls := flag.Int("max-calls", 6, "hard cap on live provider calls")
	flag.Parse()
	if *dbPath == "" {
		log.Fatal("-db is required (use a copy of the app database)")
	}
	ctx := context.Background()
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	// Ran inside store.Open before FAZ 6C; see internal/startup.
	if err := startup.MigrateLegacySavedSearches(ctx, st); err != nil {
		log.Printf("migrate saved searches: %v", err)
	}
	defer st.Close()

	prof, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("profile: %d facts, version %s\n", len(profile.Facts(prof)), profile.MatchVersion(prof))

	var calls atomic.Int32
	mgr := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	mgr.Factory = func(cfg model.ProviderConfig, _ string) (llm.Provider, error) {
		p, err := llm.NewCLI(cfg.ID, llm.Kind(cfg.Kind), cfg.CLIPath)
		if err != nil {
			return nil, err
		}
		return capped{Provider: p, calls: &calls, max: int32(*maxCalls)}, nil
	}
	eng := match.NewEngine(st, mgr, func() (*profile.Profile, error) { return prof, nil })
	eng.Embedder = func(ctx context.Context, cfg match.EmbeddingConfig) (match.Embedder, error) {
		return match.ResolveEmbedder(ctx, cfg, mgr.Provider)
	}

	if *pre > 0 {
		f := model.JobFilter{Types: []model.EmploymentType{model.EmploymentInternship, model.EmploymentNewGrad}, HideClosed: true}
		jobIDs, err := st.JobIDs(ctx, f, *pre)
		if err != nil {
			log.Fatal(err)
		}
		eng.LLM = nil // free stages only
		start := time.Now()
		res, err := eng.Execute(ctx, match.RunRequest{IDs: jobIDs, Force: true})
		fmt.Printf("free stages over %d jobs in %.1fs: %+v err=%v\n", len(jobIDs), time.Since(start).Seconds(), res, err)
		for _, status := range []string{model.MatchPrefiltered, model.MatchFilteredOut} {
			list, _ := st.ListJobs(ctx, model.JobFilter{Types: f.Types, HideClosed: true, Sort: "match"}, model.Page{Limit: 500})
			n := 0
			for _, it := range list.Items {
				if it.MatchStatus != status {
					continue
				}
				if n++; n > 12 {
					break
				}
				fmt.Printf("  %-12s pre=%.2f  %-14s %s | %s\n", status, it.MatchPre, it.Company, it.Title, it.City)
			}
		}
	}

	if *ids != "" {
		var jobIDs []int64
		for _, s := range strings.Split(*ids, ",") {
			n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
			if err != nil {
				log.Fatal(err)
			}
			jobIDs = append(jobIDs, n)
		}
		eng.LLM = mgr
		start := time.Now()
		res, err := eng.Execute(ctx, match.RunRequest{IDs: jobIDs, Selected: true, Force: true})
		fmt.Printf("\nrerank: %+v err=%v (%.0fs, %d provider calls)\n", res, err, time.Since(start).Seconds(), calls.Load())
		for _, id := range jobIDs {
			j, err := st.GetJob(ctx, id)
			if err != nil {
				fmt.Println(id, err)
				continue
			}
			fmt.Printf("\n== %d %s | %s | %s  -> %s score=%.0f\n", id, j.Title, j.Company, j.City, j.MatchStatus, j.MatchScore)
			if r := j.MatchReasons; r != nil {
				for _, f := range r.Filter.Failed {
					fmt.Printf("   FILTER %s: %s\n", f.Filter, f.Detail)
				}
				fmt.Printf("   verdict: %s\n   capped=%v prefilter=%.2f(%s)\n", r.Verdict, r.Capped, r.Prefilter, r.Method)
				for _, row := range r.Rubric {
					fmt.Printf("   [%-8s %-6s %s] %s  facts=%v | %s\n", row.Status, row.Weight, row.WeightSource, row.Text, row.FactIDs, row.Note)
				}
				fmt.Printf("   gaps: %v\n", r.Gaps)
			}
		}
		sum, _ := st.UsageSummary(ctx)
		fmt.Printf("\nusage: %+v\n", sum)
	}
}
