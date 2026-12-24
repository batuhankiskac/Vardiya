// Command autopilotcheck runs ONE real autopilot pass (claude CLI provider,
// small budgets) against a throwaway COPY of the user's data directory and
// prints what the funnel did. It is a manual live check (network, the user's
// claude login and quota), not part of go test:
//
//	go run ./cmd/autopilotcheck                      # copies ~/Library/Application Support/Vardiya
//	go run ./cmd/autopilotcheck -src DIR -extract 5 -rerank 3
//
// The source directory is only read (db, -wal, -shm and profile.yaml are
// copied byte for byte into a temp dir, which is kept and printed so the
// result can be inspected). Nothing is ever written to the source.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// memKeys is a KeyStore that never touches the OS keychain (CLI providers
// need no key).
type memKeys struct{}

func (memKeys) Get(string) (string, error) { return "", llm.ErrNoKey }
func (memKeys) Set(string, string) error   { return nil }
func (memKeys) Delete(string) error        { return nil }

func main() {
	home, _ := os.UserHomeDir()
	src := flag.String("src", filepath.Join(home, "Library", "Application Support", "Vardiya"), "data dir to copy (read only)")
	maxExtract := flag.Int("extract", 5, "extraction budget")
	maxRerank := flag.Int("rerank", 3, "rerank budget")
	mdl := flag.String("model", "haiku", "claude CLI model")
	timeout := flag.Duration("timeout", 8*time.Minute, "overall limit")
	flag.Parse()

	tmp, err := os.MkdirTemp("", "vardiya-autopilotcheck-")
	must(err)
	for _, f := range []string{"vardiya.db", "vardiya.db-wal", "vardiya.db-shm", "profile.yaml"} {
		if err := copyFile(filepath.Join(*src, f), filepath.Join(tmp, f)); err != nil && !os.IsNotExist(err) {
			must(err)
		}
	}
	fmt.Println("working copy:", tmp)

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	st, err := store.Open(filepath.Join(tmp, "vardiya.db"))
	must(err)
	defer st.Close()

	// Provider and routing live in the copy only.
	must(st.SaveProvider(ctx, model.ProviderConfig{ID: "cli_claude", Name: "Claude Code (abonelik)", Kind: string(llm.KindCLIClaude), Preset: "cli_claude", Model: *mdl, MaxConcurrency: 2}))
	mgr := llm.NewManager(llm.NewDeps(st), memKeys{})
	for _, class := range []string{llm.ClassBulk, llm.ClassQuality} {
		must(mgr.SetRoute(ctx, class, llm.Route{ProviderID: "cli_claude", Model: *mdl}))
	}
	// Enabled long ago so the copy's existing jobs count as "new since enabling".
	cfg := autopilot.Settings{Enabled: true, MaxExtractPerDay: *maxExtract, MaxRerankPerDay: *maxRerank, RerankTopK: *maxRerank, EnabledAt: "2020-01-01T00:00:00Z"}
	must(saveSettings(ctx, st, cfg))

	pipe := pipeline.New(st, mgr)
	must(pipe.Start(ctx))
	profFile := profile.File{Path: filepath.Join(tmp, profile.FileName)}
	engine := match.NewEngine(st, mgr, profFile.Load)
	ap := autopilot.New(st, profFile.Load, pipe, engine)
	ap.Busy = func() string {
		if engine.Active() {
			return "eşleştirme sürüyor"
		}
		return ""
	}

	var total autopilot.RunReport
	for i := 1; ctx.Err() == nil; i++ {
		rep, err := ap.Run(ctx, "check")
		fmt.Printf("run %d: %+v err=%v\n", i, rep, err)
		total.ExtractCalls += rep.ExtractCalls
		total.RerankCalls += rep.RerankCalls
		stt := ap.Status(ctx)
		fmt.Printf("  funnel: candidate=%d extracting=%d ready=%d rankedToday=%d skippedToday=%d | extract %d/%d rerank %d/%d\n",
			stt.Funnel.Candidate, stt.Funnel.Extracting, stt.Funnel.Ready, stt.Funnel.RankedDay, stt.Funnel.SkippedDay,
			stt.Extract.Used, stt.Extract.Cap, stt.Rerank.Used, stt.Rerank.Cap)
		if stt.Funnel.Extracting == 0 && (stt.Funnel.Ready == 0 || stt.Rerank.Left == 0) && i > 1 {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Second):
		}
	}

	rows, err := st.DB().QueryContext(context.Background(), `SELECT j.match_score, j.company, j.title, a.stage, a.reason FROM autopilot_jobs a
		JOIN jobs j ON j.id = a.job_id WHERE a.stage = 'ranked' ORDER BY j.match_score DESC LIMIT 10`)
	must(err)
	defer rows.Close()
	fmt.Println("ranked jobs:")
	for rows.Next() {
		var score float64
		var company, title, stage, reason string
		must(rows.Scan(&score, &company, &title, &stage, &reason))
		fmt.Printf("  %5.1f  %s — %s\n", score, company, title)
	}
	fmt.Printf("totals: extractions=%d reranks=%d (working copy kept at %s)\n", total.ExtractCalls, total.RerankCalls, tmp)
}

func saveSettings(ctx context.Context, st *store.Store, c autopilot.Settings) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return st.SetSetting(ctx, autopilot.SettingKey, string(b))
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "autopilotcheck:", err)
		os.Exit(1)
	}
}
