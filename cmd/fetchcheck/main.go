// Command fetchcheck runs one real FetchAll over the embedded company list
// into a throwaway SQLite database and prints per-company results and totals.
// It is a manual integration check (network required), not part of go test:
//
//	go run ./cmd/fetchcheck            # temp db, deleted afterwards
//	go run ./cmd/fetchcheck -db x.db   # keep the db for inspection
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/batuhankiskac/vardiya/data"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func main() {
	dbPath := flag.String("db", "", "database path (default: temp file, removed at exit)")
	only := flag.String("only", "", "fetch a single company slug")
	flag.Parse()

	if *dbPath == "" {
		dir, err := os.MkdirTemp("", "vardiya-fetchcheck-")
		if err != nil {
			fail(err)
		}
		defer os.RemoveAll(dir)
		*dbPath = filepath.Join(dir, "check.db")
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		fail(err)
	}
	defer st.Close()
	companies, err := data.Companies()
	if err != nil {
		fail(err)
	}
	ctx := context.Background()
	if err := st.SyncCompanies(ctx, companies); err != nil {
		fail(err)
	}

	c := collect.New(st, sources.DefaultRegistry(), collect.Options{
		Emit: func(p model.FetchProgress) {
			if p.Current != "" && p.Running {
				fmt.Fprintf(os.Stderr, "\r%d/%d %-20s", p.Done, p.Total, p.Current)
			}
		},
	})
	start := time.Now()
	var p model.FetchProgress
	if *only != "" {
		p, err = c.FetchCompanies(ctx, *only)
	} else {
		p, err = c.FetchAll(ctx)
	}
	if err != nil {
		fail(err)
	}
	fmt.Fprintln(os.Stderr)

	statuses, err := st.SourceStatuses(ctx)
	if err != nil {
		fail(err)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "COMPANY\tATS\tOPEN\tMS\tERROR")
	working := 0
	for _, s := range statuses {
		if s.LastFetchAt == "" {
			continue
		}
		if s.LastError == "" && s.JobCount > 0 {
			working++
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%s\n", s.Company.Slug, s.Company.ATS, s.JobCount, s.LastDuration, s.LastError)
	}
	tw.Flush()
	stats, err := st.Stats(ctx)
	if err != nil {
		fail(err)
	}
	fmt.Printf("\ncompanies: %d fetched, %d failed, %d working with postings\n", p.Done, p.Failed, working)
	fmt.Printf("postings returned: %d, jobs stored: %d (open %d)\n", p.JobsSeen, stats.Jobs, stats.Open)
	fmt.Printf("internships: %d, new grad: %d, Turkey: %d, remote: %d\n", stats.Internships, stats.NewGrad, stats.Turkey, stats.Remote)
	fmt.Printf("elapsed: %s\n", time.Since(start).Round(time.Second))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "fetchcheck:", err)
	os.Exit(1)
}
