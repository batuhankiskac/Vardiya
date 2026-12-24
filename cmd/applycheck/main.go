// Command applycheck is the live check of the v0.4 application package on a
// COPY of the app database and profile (never the app's own):
//
//	cp ~/Library/Application\ Support/Vardiya/{vardiya.db*,profile.yaml} /tmp/ac/
//	go run ./cmd/applycheck -db /tmp/ac/vardiya.db -profile /tmp/ac/profile.yaml -job 339 -lang en -max-calls 8
//
// It generates one full package through the `claude` CLI provider (quality
// route: sonnet, bulk route: haiku), renders the PDF into -out, runs the ATS
// check and prints the validator flags. Every provider call is counted and
// the run refuses to exceed -max-calls.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/batuhankiskac/vardiya/internal/apply"
	"github.com/batuhankiskac/vardiya/internal/llm"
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
	fmt.Printf("  [live call %d/%d model=%s]\n", c.calls.Load(), c.max, r.Model)
	return c.Provider.Complete(ctx, r)
}

func main() {
	dbPath := flag.String("db", "", "COPY of the database (required)")
	profPath := flag.String("profile", "", "COPY of profile.yaml (required)")
	jobID := flag.Int64("job", 0, "job id (required)")
	lang := flag.String("lang", "en", "package language: en | tr")
	maxCalls := flag.Int("max-calls", 8, "hard cap on live provider calls")
	out := flag.String("out", filepath.Join(os.TempDir(), "vardiya-applycheck"), "data dir for generated files")
	seed := flag.String("seed-skills", "", "comma separated required skills written into the job of the COPY (used when the job is not extracted)")
	flag.Parse()
	if *dbPath == "" || *profPath == "" || *jobID == 0 {
		log.Fatal("-db, -profile and -job are required (use COPIES of the app files)")
	}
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
	if *seed != "" {
		var q []string
		for _, s := range strings.Split(*seed, ",") {
			q = append(q, fmt.Sprintf("%q", strings.TrimSpace(s)))
		}
		if _, err := st.DB().ExecContext(ctx, `UPDATE jobs SET skills_required = ? WHERE id = ?`, "["+strings.Join(q, ",")+"]", *jobID); err != nil {
			log.Fatal(err)
		}
	}

	var calls atomic.Int32
	mgr := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	mgr.Factory = func(cfg model.ProviderConfig, _ string) (llm.Provider, error) {
		p, err := llm.NewCLI(cfg.ID, llm.Kind(cfg.Kind), cfg.CLIPath)
		if err != nil {
			return nil, err
		}
		return capped{Provider: p, calls: &calls, max: int32(*maxCalls)}, nil
	}
	// Quality (selection, rephrase, letter, answers) on sonnet; the bulk
	// faithfulness check on haiku. Only the COPY's routing is touched.
	models := map[string]string{llm.ClassQuality: "sonnet", llm.ClassBulk: "haiku"}
	for _, class := range llm.Classes {
		if err := mgr.SetRoute(ctx, class, llm.Route{ProviderID: "cli_claude", Model: models[class]}); err != nil {
			log.Fatal(err)
		}
	}

	file := profile.File{Path: *profPath}
	eng := &apply.Engine{Store: st, Profile: file.Load, LLM: mgr, DataDir: *out}
	start := time.Now()
	view, err := eng.Generate(ctx, *jobID, *lang, "", func(stage string, step, total int) {
		fmt.Printf("== %d/%d %s (%.0fs)\n", step, total, stage, time.Since(start).Seconds())
	})
	if err != nil {
		log.Fatalf("generate: %v (provider calls: %d)", err, calls.Load())
	}
	fmt.Printf("\nJOB: %s | %s  lang=%s  profile stale=%v\n", view.Job.Company, view.Job.Title, view.Lang, view.Stale)
	fmt.Printf("selection: %v\n  skills: %v\n  rationale: %s\n  dropped ids: %v\n", view.Selection.FactIDs, view.Emphasized, view.Selection.Rationale, view.Selection.Dropped)
	fmt.Println("\nCV BULLETS")
	for _, b := range view.BulletViews {
		fmt.Printf("- [%s] %s\n    master: %s\n", b.FactID, b.Text, b.Master)
		if b.Entail != nil {
			fmt.Printf("    entailment: %s %s\n", b.Entail.Verdict, b.Entail.Reason)
		}
		for _, f := range b.Flags {
			fmt.Printf("    FLAG %s %s %q: %s\n", f.Severity, f.Kind, f.Term, f.Message)
		}
	}
	fmt.Printf("\nLETTER (%d words) cites %v\n%s\n", view.LetterWords, view.Letter.FactIDs, view.Letter.Text)
	for _, f := range view.LetterFlags {
		fmt.Printf("  FLAG %s %s %q: %s\n", f.Severity, f.Kind, f.Term, f.Message)
	}
	fmt.Println("\nANSWERS")
	for _, a := range view.AnswerViews {
		fmt.Printf("- %s [%s] %s\n    %s\n", a.Question, a.Source, a.Note, a.Text)
		for _, f := range a.Flags {
			fmt.Printf("    FLAG %s %s %q: %s\n", f.Severity, f.Kind, f.Term, f.Message)
		}
	}
	fmt.Println("\nKEYWORDS")
	for _, k := range view.Keywords {
		fmt.Printf("- %-12s required=%v %s %v\n", k.Term, k.Required, k.Status, k.FactIDs)
	}
	fmt.Printf("\nwarnings: %v\nflags: %d errors, %d warnings\n", view.Warnings, view.FlagErrors, view.FlagWarns)

	folder, pdf, err := eng.WriteFiles(ctx, *jobID)
	if err != nil {
		log.Fatalf("render: %v", err)
	}
	fmt.Printf("\nPDF: %s\nfolder: %s\n", pdf, folder)
	rep, err := eng.CheckATS(ctx, *jobID)
	if err != nil {
		log.Fatalf("ats: %v", err)
	}
	fmt.Printf("\nATS (%s, %d page(s), ok=%v)\n", rep.Method, rep.Pages, rep.OK)
	for _, c := range rep.Checks {
		fmt.Printf("  [%v] %s: %s\n", c.OK, c.Name, c.Detail)
	}
	fmt.Printf("\nlive provider calls: %d (cap %d), %.0fs total\n", calls.Load(), *maxCalls, time.Since(start).Seconds())
	if err := os.WriteFile(filepath.Join(folder, "extracted.txt"), []byte(rep.Text), 0o644); err != nil {
		log.Print(err)
	}
}
