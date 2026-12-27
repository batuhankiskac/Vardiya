package store

import (
	"context"
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Version 0.9.2 stored the country "UK"; the filters ask for "GB" now.
func TestBughuntR36COldCountryUK(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, cc := range []string{"UK", "GB", "UA", "TR"} {
		if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{{CanonicalKey: cc, Source: "lever", SourceID: cc, URL: "https://x.example/" + cc,
			Title: "Nurse", Company: "Globex", CompanySlug: "globex", LocationText: "Remote", Country: cc, Remote: "remote", DescriptionText: "d"}}); err != nil {
			t.Fatal(err)
		}
	}
	views := map[string][]string{"a": {"UK"}, "b": {"GB", "UK", "TR"}, "c": {"TR"}, "d": {}}
	for name, cc := range views {
		if _, err := st.CreateSavedSearch(ctx, name, model.JobFilter{Countries: cc, Query: "nurse"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`DELETE FROM schema_migrations WHERE version BETWEEN 1241 AND 1245`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if l, err := st.ListJobs(ctx, model.JobFilter{Countries: []string{"GB"}}, model.Page{}); err != nil || l.Total != 2 {
		t.Errorf("GB finds %d jobs, want 2 %v", l.Total, err)
	}
	list, err := st.ListSavedSearches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"a": {"GB"}, "b": {"GB", "TR"}, "c": {"TR"}, "d": {}}
	for _, v := range list {
		if !slices.Equal(v.Filter.Countries, want[v.Name]) || v.Filter.Query != "nurse" {
			t.Errorf("view %s: %+v, want countries %v", v.Name, v.Filter, want[v.Name])
		}
	}
}
