package store

import (
	"bytes"
	"encoding/csv"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The job list in the CSV follows the app: a merged copy is no job of its own,
// and the deadline the user set replaces the one of the posting.
func TestBughuntR30DJobsCSVMatchesApp(t *testing.T) {
	s := openTest(t)
	a := job("Acme", "Nurse", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "a")
	a.DeadlineAt = "2027-01-31T20:59:59Z"
	b := job("Acme Health", "Nurse", "Ankara", model.EmploymentFullTime, model.RemoteOnsite, "b")
	c := job("Beta", "Cook", "Izmir", model.EmploymentFullTime, model.RemoteOnsite, "c")
	c.DeadlineAt = "2027-02-28T20:59:59Z"
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b, c}); err != nil {
		t.Fatal(err)
	}
	id := func(company string) (n int64) {
		if err := s.DB().QueryRow(`SELECT id FROM jobs WHERE company = ?`, company).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := s.SaveTracking(ctx, id("Acme"), model.TrackingUpdate{DeadlineAt: "2027-01-10T14:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeJobs(ctx, id("Acme Health"), id("Acme"), "2026-12-17T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	n, err := s.JobsCSV(ctx, &buf)
	if err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(bytes.NewReader(buf.Bytes()[3:])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if n != list.Total || len(recs) != n+1 {
		t.Fatalf("csv has %d jobs (%d rows), the list %d", n, len(recs)-1, list.Total)
	}
	got := map[string]string{}
	for _, r := range recs[1:] {
		got[r[2]] = r[15]
	}
	if got["Acme"] != "2027-01-10T14:00:00Z" || got["Beta"] != "2027-02-28T20:59:59Z" {
		t.Errorf("deadlines = %v", got)
	}
}

// "H&M" was searched as "h*" and "m*", which nearly every posting contains.
func TestBughuntR30DSearchAmpersand(t *testing.T) {
	s := openTest(t)
	var jobs []model.Job
	for i, c := range []struct{ title, company, text string }{
		{"Satış Danışmanı", "H&M", "Mağazada satış."},
		{"Store Manager", "H & M Hennes", "Lead the store."},
		{"Hemşire", "Umut Hastanesi", "Hasta bakımı ve müşteri ilişkileri; rapor, düzen."},
		{"R&D Engineer", "Globex", "New products."},
		{"C++ & C# Developer", "Initech", "Tools."},
		{"Uzman", "Beta", "Satış ve Pazarlama ekibi"},
	} {
		j := job(c.company, c.title, "Ankara", model.EmploymentFullTime, model.RemoteOnsite, string(rune('a'+i)))
		j.DescriptionText = c.text
		jobs = append(jobs, j)
	}
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{
		"H&M": 2, "h & m": 2, "h&": 3, "H&M satış": 1, "R&D": 1, "r&d eng": 1, "& hemşire": 1,
		"Satış & Pazarlama": 1, "satış&pazarlama": 1, "hemşire umut": 1, "&": 4, "C++ & C#": 1, "c & c++": 1,
	} {
		l, err := s.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		if l.Total != want {
			t.Errorf("search %q: %d jobs, want %d (%s)", q, l.Total, want, FTSQuery(q))
		}
	}
}
