package collect

import (
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR45TitlesReadAgain(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rows := []struct{ title, level, kind, wantLevel, wantKind string }{
		{"Genel Müdürlük Güvenlik Görevlisi", "director", "full_time", "", "full_time"},
		{"Junior Product Manager", "manager", "full_time", "junior", "full_time"},
		{"Avukat (Stajını Tamamlamış)", "intern", "internship", "", "unknown"},
		{"Barista (Full Time / Part Time)", "", "part_time", "", "unknown"},
		{"Satış Müdürü", "manager", "full_time", "manager", "full_time"},
		{"Stajyer Avukat", "intern", "internship", "intern", "internship"},
		{"Yarı Zamanlı Kasiyer", "", "part_time", "", "part_time"},
		{"Marketing Specialist Intern", "intern", "internship", "intern", "internship"},
		{"Stajyer Müşteri Sorumlusu", "intern", "internship", "intern", "internship"},
		{"Finance Co-op", "intern", "internship", "intern", "internship"},
		{"Associate Director", "director", "full_time", "director", "full_time"},
		{"Assistant Manager", "manager", "full_time", "manager", "full_time"},
		{"Kasiyer", "", "internship", "", "internship"}, // the board said so
	}
	ids := map[string]int64{}
	for i, r := range rows {
		id := string(rune('a' + i))
		got, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{{CanonicalKey: id, Source: model.ATSManual, SourceID: id, URL: "https://x/" + id,
			Title: r.title, Company: "Acme", CompanySlug: "acme", EmploymentType: model.EmploymentType(r.kind), Seniority: r.level,
			Postings: []model.Posting{{Source: model.ATSManual, SourceID: id, URL: "https://x/" + id}}}})
		if err != nil {
			t.Fatal(err)
		}
		ids[r.title] = got[0]
	}
	if err := st.SetSetting(ctx, SettingTitlesAgain, "pending"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadTitlesAgainOnce(ctx, st); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		j, err := st.GetJob(ctx, ids[r.title])
		if err != nil || j.Seniority != r.wantLevel || string(j.EmploymentType) != r.wantKind {
			t.Errorf("%s: %q %q, want %q %q (%v)", r.title, j.Seniority, j.EmploymentType, r.wantLevel, r.wantKind, err)
		}
	}
	if n, err := ReadTitlesAgainOnce(ctx, st); n != 0 || err != nil {
		t.Errorf("second run: %d %v", n, err)
	}
}
