package store

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Passing check: 1,203 rows with hostile text survive an export unchanged.
func TestBughuntR17CCSVRoundTrip(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	titles := []string{"=HYPERLINK(\"http://x\")", "+1", "-2+3", "@SUM(A1)", "\t=1", "Satır\nbir \"iki\", üç", "Şoför; Ğ", "a\r\nb"}
	var jobs []model.Job
	for i := range 1203 {
		jobs = append(jobs, model.Job{CanonicalKey: fmt.Sprint(i), Source: model.ATSLever, SourceID: fmt.Sprint(i), URL: "https://x/", Title: titles[i%len(titles)], Company: "A", CompanySlug: "a"})
	}
	if _, _, err := st.UpsertJobs(context.Background(), "2026-12-01T00:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if n, err := st.JobsCSV(context.Background(), &b); err != nil || n != 1203 {
		t.Fatal(n, err)
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(b.String(), "\ufeff"))).ReadAll()
	if err != nil || len(recs) != 1204 {
		t.Fatal(len(recs), err)
	}
	for i, r := range recs[1:] {
		want := strings.ReplaceAll(titles[i%len(titles)], "\r\n", "\n")
		if got := strings.TrimPrefix(r[1], "'"); got != want || strings.ContainsAny(r[1][:1], "=+-@\t") {
			t.Fatalf("row %d: %q want %q", i, r[1], want)
		}
	}
}
