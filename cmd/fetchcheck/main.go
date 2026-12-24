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
	"strings"
	"text/tabwriter"
	"time"

	"github.com/batuhankiskac/vardiya/data"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/startup"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func main() {
	dbPath := flag.String("db", "", "database path (default: temp file, removed at exit)")
	only := flag.String("only", "", "fetch a single company slug")
	adhoc := flag.String("adhoc", "", "fetch one board without any database, as <ats>:<board> (e.g. workable:yodeck) and print the normalized jobs")
	flag.Parse()

	if *adhoc != "" {
		adhocFetch(*adhoc)
		return
	}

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
	// Ran inside store.Open before FAZ 6C; see internal/startup.
	if err := startup.MigrateLegacySavedSearches(context.Background(), st); err != nil {
		fail(err)
	}
	companies, err := data.Companies()
	if err != nil {
		fail(err)
	}
	ctx := context.Background()
	if err := st.SyncCompanies(ctx, companies); err != nil {
		fail(err)
	}

	// The default client is the production one: since FAZ 6A it carries the
	// SSRF dial guard and the per-hop redirect policy, installed inside
	// collect. That is intentional here too: fetchcheck fetches the real,
	// public company boards (network required), so the guard refuses nothing
	// and the tool verifies the same client behavior production runs. Tests
	// that must fetch loopback/httptest servers opt out via
	// collect.Options.AllowNonPublic instead.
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

// adhocFetch runs one adapter through the production polite client (rate
// limit, User-Agent, 429 backoff) and prints what the adapter understood.
// Nothing is stored; use it to verify an adapter against a live endpoint.
func adhocFetch(spec string) {
	ats, board, ok := strings.Cut(spec, ":")
	if !ok {
		fail(fmt.Errorf("-adhoc wants <ats>:<board>, got %q", spec))
	}
	src, ok := sources.DefaultRegistry()[model.ATS(ats)]
	if !ok {
		fail(fmt.Errorf("unknown ats %q", ats))
	}
	// NewPoliteClient is the production client (rate limit, User-Agent, SSRF
	// dial guard, per-hop redirect policy); -adhoc fetches a real public
	// board, so the guard stays on — same reasoning as in main.
	client := collect.NewPoliteClient(time.Second, map[string]time.Duration{"apply.workable.com": 3 * time.Second}, 30*time.Second)
	res, err := src.Fetch(context.Background(), client, sources.Request{Company: model.Company{Slug: board, Name: board, ATS: model.ATS(ats), Board: board}})
	if err != nil {
		fail(err)
	}
	fmt.Printf("%d jobs\n", len(res.Jobs))
	for _, j := range res.Jobs {
		fmt.Printf("%s | %s | %s | type=%s remote=%s country=%s posted=%s | desc=%d bytes\n  %s\n", j.SourceID, j.Title, j.LocationText, j.EmploymentHint, j.RemoteHint, j.CountryHint, j.PostedAt, len(j.DescriptionHTML), j.URL)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "fetchcheck:", err)
	os.Exit(1)
}
