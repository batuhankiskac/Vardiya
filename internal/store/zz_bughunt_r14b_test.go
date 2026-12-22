package store

import (
	"bytes"
	"encoding/csv"
	"math/rand"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR14BCSVRoundTrip(t *testing.T) {
	s := openTest(t)
	r := rand.New(rand.NewSource(3))
	parts := []string{"İ", "ı", "ş", "\"", ",", ";", "\n", "=", "+", "-", "@", " ", "\t", "a", "😀", "'"}
	want := []string{}
	for i := 0; i < 700; i++ {
		var b strings.Builder
		for k := r.Intn(8); k >= 0; k-- {
			b.WriteString(parts[r.Intn(len(parts))])
		}
		want = append(want, b.String())
		if _, err := s.DB().Exec(`INSERT INTO jobs(canonical_key, title, company, company_slug, source, source_id, url, first_seen_at, last_seen_at, notes) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			i, "T", "Örnek", "ornek", "lever", i, "https://example.com", "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z", b.String()); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	n, err := s.JobsCSV(ctx, &buf)
	if err != nil || n != 700 {
		t.Fatal(n, err)
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(buf.String(), "\ufeff"))).ReadAll()
	if err != nil || len(recs) != 701 {
		t.Fatal(len(recs), err)
	}
	for i, rec := range recs[1:] {
		got := rec[len(rec)-1]
		if got != want[i] && got != "'"+want[i] {
			t.Fatalf("%q -> %q", want[i], got)
		}
		if strings.ContainsRune("=+-@\t", rune(got[0])) {
			t.Fatalf("formula cell %q", got)
		}
	}
	_ = model.Job{}
}
