package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR44SearchArGe(t *testing.T) {
	s := openTest(t)
	a := job("Acme", "Ar-Ge Mühendisi", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "1")
	a.DescriptionText = "Ürün tasarımı"
	b := job("Beta", "Satış Danışmanı", "İzmir", model.EmploymentFullTime, model.RemoteOnsite, "2")
	b.DescriptionText = "Takım arkadaşı arıyoruz. Geniş çevre, gelişime açık, genç ekip."
	c := job("Gamma", "Dış Ticaret Uzmanı", "Bursa", model.EmploymentFullTime, model.RemoteOnsite, "3")
	c.DescriptionText = "En az 3 yıl ekip deneyimi"
	r6cUpsert(t, s, a, b, c)
	for q, want := range map[string]int{"Ar-Ge": 1, "ar-ge mühendisi": 1, "e-ticaret": 0} {
		r, err := s.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Total != want {
			t.Errorf("search %q finds %d postings, want %d", q, r.Total, want)
		}
	}
}

func TestR44TitlesReadAgain(t *testing.T) {
	st := openTest(t)
	rows := []struct{ title, level, kind, wantLevel, wantKind string }{
		{"Genel Müdürlük Güvenlik Görevlisi", "director", "full_time", "", "full_time"},
		{"Junior Product Manager", "manager", "full_time", "", "full_time"},
		{"Avukat (Stajını Tamamlamış)", "intern", "internship", "", "unknown"},
		{"Barista (Full Time / Part Time)", "", "part_time", "", "unknown"},
		{"Satış Müdürü", "manager", "full_time", "manager", "full_time"},
		{"Stajyer Avukat", "intern", "internship", "intern", "internship"},
		{"Yarı Zamanlı Kasiyer", "", "part_time", "", "part_time"},
	}
	if _, err := st.db.Exec(`INSERT INTO companies(slug, name, ats, board) VALUES ('x-ilan', 'İlan Panosu', 'x-ilan', 'b')`); err != nil {
		t.Fatal(err)
	}
	for i, r := range rows {
		j := job("Acme", r.title, "Ankara", model.EmploymentType(r.kind), model.RemoteOnsite, string(rune('a'+i)))
		j.Seniority = r.level
		r6cUpsert(t, st, j)
	}
	feed := job("İlan Panosu", "Garson", "", model.EmploymentFullTime, model.RemoteOnsite, "f1")
	feed.Source, feed.CompanySlug, feed.CanonicalKey = "x-ilan", "x-ilan", "ilan panosu|garson|"
	feed.Postings = []model.Posting{{Source: "x-ilan", SourceID: "f1", URL: feed.URL}, {Source: "x-ilan", SourceID: "f2", URL: "https://x/f2"}}
	r6cUpsert(t, st, feed)
	if _, err := st.db.Exec(`DELETE FROM schema_migrations WHERE version >= 1244`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		var level, kind string
		if err := st.db.QueryRow(`SELECT seniority, employment_type FROM jobs WHERE title = ?`, r.title).Scan(&level, &kind); err != nil || level != r.wantLevel || kind != r.wantKind {
			t.Errorf("%s: %q %q, want %q %q (%v)", r.title, level, kind, r.wantLevel, r.wantKind, err)
		}
	}
	var key string
	var n int
	if err := st.db.QueryRow(`SELECT canonical_key, (SELECT COUNT(*) FROM job_sources s WHERE s.job_id = jobs.id) FROM jobs WHERE title = 'Garson'`).Scan(&key, &n); err != nil || key != "ilan panosu|garson||f1" || n != 1 {
		t.Errorf("feed posting: key %q with %d sources (%v)", key, n, err)
	}
}
