package store

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r19Store(t *testing.T, n int) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var jobs []model.Job
	for i := range n {
		text := strings.Repeat(fmt.Sprintf("Geliştirici aranıyor, deneyim %d. ", i), 130)
		if i%10 == 0 {
			text += "C++"
		}
		title := fmt.Sprintf("Engineer %d", i)
		jobs = append(jobs, model.Job{CanonicalKey: "c|" + title, Source: model.ATSLever, SourceID: title, URL: "https://x.example", Title: title,
			Company: "Acme", CompanySlug: "acme", City: "istanbul", Remote: model.RemoteUnknown, DescriptionText: text, DescriptionHTML: text})
	}
	if _, _, err := st.UpsertJobs(context.Background(), "2026-12-16T10:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestBughuntR19SignedSearch(t *testing.T) {
	st := r19Store(t, 4000)
	start := time.Now()
	list, err := st.ListJobs(context.Background(), model.JobFilter{Query: "C++"}, model.Page{})
	d := time.Since(start)
	if err != nil || list.Total != 400 {
		t.Fatalf("total %d %v", list.Total, err)
	}
	if d > 700*time.Millisecond {
		t.Fatalf("a search for C++ over 4000 jobs held the database for %v", d)
	}
}

// The counts must come from an index: in the table these columns lie behind
// the description, so every count reads the whole file.
func TestBughuntR19ListCountsUseAnIndex(t *testing.T) {
	st := r19Store(t, 10)
	where, args := buildWhere(model.JobFilter{HideClosed: true, HideStale: true}, dimNone)
	rows, err := st.db.Query(`EXPLAIN QUERY PLAN SELECT COUNT(*) FROM jobs j WHERE `+where, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	plan := ""
	for rows.Next() {
		var a, b, c int
		var s string
		if err := rows.Scan(&a, &b, &c, &s); err != nil {
			t.Fatal(err)
		}
		plan += s + "\n"
	}
	if !strings.Contains(plan, "j USING COVERING INDEX") {
		t.Fatalf("plan:\n%s", plan)
	}
}
