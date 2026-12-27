package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// 1233 cleans "TRY - MONTH" and took every short pay text with a dash and no number.
func TestBughuntMigration1233KeepsPayInWords(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	want := map[string]string{
		"TRY - MONTH":        "", // the leftover it is for
		"USD - YEAR":         "",
		"35.000 - 40.000 TL": "35.000 - 40.000 TL",
		"Competitive":        "Competitive",
		"Competitive - DOE":  "Competitive - DOE",
		"Ücret - Görüşülür":  "Ücret - Görüşülür",
	}
	for p := range want {
		if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{{CanonicalKey: p, Source: "remotive", SourceID: p, URL: "https://x.example/" + p,
			Title: "Nurse", Company: "Globex", CompanySlug: "globex", DescriptionText: "d", SalaryText: p}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`DELETE FROM schema_migrations WHERE version = 1233`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for p, w := range want {
		var got string
		if err := st.db.QueryRow(`SELECT salary_text FROM jobs WHERE canonical_key = ?`, p).Scan(&got); err != nil || got != w {
			t.Errorf("%q became %q, want %q %v", p, got, w, err)
		}
	}
}
