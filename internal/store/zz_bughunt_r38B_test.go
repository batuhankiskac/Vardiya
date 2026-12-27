package store

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Jobs stored as "senior" or "manager" because of "staff" and "aday".
func TestBughuntR38BOldLevels(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	jobs := []struct {
		title, level string
		src          map[string]string
		want         string
	}{
		{"Staff Nurse", "senior", nil, ""}, {"Yönetici Adayı", "manager", nil, ""}, {"Mağaza Müdür Adayı", "manager", nil, ""}, {"Lead Generation Specialist", "lead", nil, ""},
		{"Kıdemli Hemşire", "senior", nil, "senior"}, {"Staffing Manager", "manager", nil, "manager"},
		{"Staff Nurse II", "senior", map[string]string{"seniority": SrcLLM}, "senior"},
	}
	for _, c := range jobs {
		ids, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{{CanonicalKey: c.title, Source: "lever", SourceID: c.title, URL: "https://x.example/1",
			Title: c.title, Company: "Globex", CompanySlug: "globex", Seniority: c.level, FieldSrc: c.src}})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SaveMatch(ctx, ids[0], MatchRecord{Status: model.MatchFilteredOut, Profile: "v"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`DELETE FROM schema_migrations WHERE version BETWEEN 1243 AND 1245`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, c := range jobs {
		var level, status string
		if err := st.db.QueryRow(`SELECT seniority, match_status FROM jobs WHERE title = ?`, c.title).Scan(&level, &status); err != nil {
			t.Fatal(err)
		}
		if level != c.want || (status == "") != (c.want == "") {
			t.Errorf("%s: level %q, want %q; match %q", c.title, level, c.want, status)
		}
	}
}

// An opening that is published again does not keep the deadline and pay of the
// old posting; one that is only edited or listed twice does.
func TestBughuntR38BPublishedAgain(t *testing.T) {
	ctx := context.Background()
	const old, later = "2026-06-30T20:59:59Z", "2026-12-31T20:59:59Z"
	for name, c := range map[string]struct {
		id, seen, deadline, text string
		read, user               bool
		want                     string
	}{
		"new posting without a deadline":      {id: "2", seen: "2026-12-01T00:00:00Z", text: "t2"},
		"new posting with one, old one read":  {id: "2", seen: "2026-12-01T00:00:00Z", text: "t2", deadline: later, read: true, want: later},
		"new posting, old one read":           {id: "2", seen: "2026-06-05T00:00:00Z", text: "t2", read: true},
		"new posting, same words":             {id: "2", seen: "2026-06-05T00:00:00Z", text: "Son gün 30 Haziran", read: true, want: old},
		"the user's own deadline":             {id: "2", seen: "2026-12-01T00:00:00Z", text: "t2", user: true, want: old},
		"same posting, deadline not repeated": {id: "1", seen: "2026-06-05T00:00:00Z", text: "t2", want: old},
	} {
		st, err := Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		j := model.Job{CanonicalKey: "globex|garson|antalya", Source: "lever", SourceID: "1", URL: "https://x.example/1", Title: "Garson", Company: "Globex",
			CompanySlug: "globex", City: "Antalya", DescriptionText: "Son gün 30 Haziran", DeadlineAt: old, SalaryText: "30.000 TL"}
		if c.read {
			j.DeadlineAt = ""
		}
		apply := func(at string, jobs ...model.Job) {
			if _, err := st.ApplyFetch(ctx, "globex", at, jobs); err != nil {
				t.Fatal(err)
			}
		}
		apply("2026-06-01T00:00:00Z", j)
		if c.read {
			if err := st.ApplyExtraction(ctx, 1, Patch{Summary: "s", DeadlineAt: old, Evidence: []model.Evidence{{Field: "deadline", Quote: "Son gün 30 Haziran"}}}, "2026-06-01T01:00:00Z"); err != nil {
				t.Fatal(err)
			}
		}
		if c.user {
			if err := st.SetUserField(ctx, 1, "deadline", old); err != nil {
				t.Fatal(err)
			}
		}
		if c.id != "1" {
			apply("2026-06-03T00:00:00Z") // taken down
		}
		j.SourceID, j.DeadlineAt, j.DescriptionText, j.SalaryText = c.id, c.deadline, c.text, ""
		apply(c.seen, j)
		got, err := st.GetJob(ctx, 1)
		if err != nil || got.DeadlineAt != c.want || got.Closed || (got.SalaryText == "") != (c.id == "2") {
			t.Errorf("%s: deadline %q, want %q; pay %q, closed %v %v", name, got.DeadlineAt, c.want, got.SalaryText, got.Closed, err)
		}
		st.Close()
	}
}
