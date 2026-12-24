// Command extractcheck is the live check of the v0.2 pipeline against real
// services, on a throwaway database (never the app's own):
//
//	go run ./cmd/extractcheck -youthall 8            # fetch a few Youthall pages (>= 2 s apart)
//	go run ./cmd/extractcheck -extract 3 -provider cli_claude -model haiku
//
// It spends real requests (and, with -extract, real LLM quota), so every run
// is explicit and capped.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/startup"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
	"github.com/batuhankiskac/vardiya/internal/youthall"
)

func main() {
	dbPath := flag.String("db", filepath.Join(os.TempDir(), "vardiya-extractcheck.db"), "throwaway database path")
	ytPages := flag.Int("youthall", 0, "fetch at most N Youthall pages (0 = skip)")
	nExtract := flag.Int("extract", 0, "extract at most N jobs with the LLM (0 = skip)")
	provider := flag.String("provider", "cli_claude", "provider preset id (cli_claude, cli_vibe)")
	modelName := flag.String("model", "haiku", "model")
	source := flag.String("source", "youthall", "only extract jobs of this source")
	flag.Parse()

	ctx := context.Background()
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	// Ran inside store.Open before FAZ 6C; see internal/startup.
	if err := startup.MigrateLegacySavedSearches(ctx, st); err != nil {
		log.Printf("migrate saved searches: %v", err)
	}

	if *ytPages > 0 {
		// NewPoliteClient is the production client (rate limit, User-Agent,
		// SSRF dial guard, per-hop redirect policy) since FAZ 6A. Kept guarded
		// on purpose: -youthall fetches the real, public youthall.com pages,
		// so the guard refuses nothing and the tool matches production. The
		// -extract path below is DB+LLM only and fetches nothing.
		client := collect.NewPoliteClient(time.Second, map[string]time.Duration{"www.youthall.com": youthall.MinInterval}, 30*time.Second)
		cr := &youthall.Crawler{Store: st, Fetcher: webfetch.New(client), MaxPages: *ytPages}
		start := time.Now()
		res, err := cr.Run(ctx)
		fmt.Printf("youthall: %+v err=%v (%.0fs)\n", res, err, time.Since(start).Seconds())
		if n, err := startup.BackfillRoleCategories(ctx, st); err == nil {
			fmt.Printf("role backfill: %d\n", n)
		}
	}

	if *nExtract > 0 {
		keys := &llm.MemoryKeys{}
		mgr := llm.NewManager(llm.NewDeps(st), keys)
		mgr.Factory = func(cfg model.ProviderConfig, key string) (llm.Provider, error) {
			p, err := llm.NewCLI(cfg.ID, llm.Kind(cfg.Kind), cfg.CLIPath)
			if err != nil {
				return nil, err
			}
			p.OnRaw = func(so, se []byte) {
				fmt.Printf("    [raw stdout %d bytes] %.600s\n", len(so), strings.ReplaceAll(string(so), "\n", " "))
				if len(se) > 0 {
					fmt.Printf("    [raw stderr] %.300s\n", se)
				}
			}
			return p, nil
		}
		pr, _ := llm.PresetByID(*provider)
		if err := st.SaveProvider(ctx, model.ProviderConfig{ID: pr.ID, Name: pr.Name, Kind: string(pr.Kind), Preset: pr.ID, Model: *modelName}); err != nil {
			log.Fatal(err)
		}
		if err := mgr.SetRoute(ctx, llm.ClassBulk, llm.Route{ProviderID: pr.ID, Model: *modelName}); err != nil {
			log.Fatal(err)
		}
		pipe := pipeline.New(st, mgr)
		filter := model.JobFilter{Sources: []model.ATS{model.ATS(*source)}, HideClosed: true}
		ids, err := st.ExtractionTargets(ctx, filter, true, *nExtract)
		if err != nil || len(ids) == 0 {
			log.Fatalf("no jobs to extract (source %q): %v", *source, err)
		}
		for _, id := range ids {
			before, _ := st.GetJob(ctx, id)
			fmt.Printf("\n== job %d: %s | %s | %s (before: type=%s remote=%s role=%s deadline=%s)\n", id, before.Title, before.Company, before.LocationText,
				before.EmploymentType, before.Remote, before.RoleCategory, before.DeadlineAt)
			start := time.Now()
			if err := pipe.ExtractJob(ctx, 0, id); err != nil {
				fmt.Printf("   FAILED: %v\n", err)
				continue
			}
			j, _ := st.GetJob(ctx, id)
			b, _ := json.MarshalIndent(map[string]any{
				"employment_type": j.EmploymentType, "remote": j.Remote, "city": j.City, "country": j.Country, "deadline": j.DeadlineAt,
				"language": j.Language, "role": j.RoleCategory, "seniority": j.Seniority, "skills_required": j.SkillsRequired,
				"skills_nice": j.SkillsNice, "requirements": j.Requirements, "summary": j.Summary, "evidence": j.Evidence, "field_src": j.FieldSrc,
			}, "   ", "  ")
			fmt.Printf("   ok in %.1fs\n   %s\n", time.Since(start).Seconds(), b)
		}
		sum, _ := st.UsageSummary(ctx)
		fmt.Printf("\nusage: %+v\n", sum)
	}
}
