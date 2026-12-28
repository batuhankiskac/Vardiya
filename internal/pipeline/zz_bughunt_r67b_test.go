package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// R67B: an employer rewrites a posting weeks later and drops the condition the
// AI had read. The old condition must not go on excluding the job.
func TestBughuntR67BDroppedRequirement(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	prof, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	cy, student := profile.ClassYearAt(prof, now)
	t.Logf("class year %d student %v", cy, student)
	const head = "Yazılım ekibimize Go bilen stajyer arıyoruz. Servis ve yemek vardır. "
	const cond = "Yalnızca 1. sınıf öğrencileri başvurabilir."
	for _, c := range []struct {
		name, text, title string
		pin               bool
		want              bool // the class year still excludes
	}{
		{"condition dropped", head + "Bütün üniversite öğrencileri başvurabilir, bölüm fark etmez.", "Go Stajyeri", false, false},
		{"control: unchanged", head + cond, "Go Stajyeri", false, true},
		{"control: other part edited", head + cond + " Ofisimiz Levent metrosunun hemen yanında bulunuyor.", "Go Stajyeri", false, true},
		{"control: listing without text", "", "Go Stajyeri", false, true},
		{"control: set by the user", head + "Bütün üniversite öğrencileri başvurabilir, bölüm fark etmez.", "Go Stajyeri", true, true},
	} {
		_, st := setup(t, &fakeLLM{})
		job := func(text string) model.Job {
			return model.Job{CanonicalKey: "acme|1", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: c.title, Company: "Acme", CompanySlug: "acme",
				City: "İstanbul", Country: "TR", Remote: model.RemoteOnsite, EmploymentType: model.EmploymentInternship, DescriptionText: text, RoleCategory: "software",
				Postings: []model.Posting{{Source: model.ATSLever, SourceID: "1", URL: "https://x/1"}}}
		}
		ids, _, err := st.UpsertJobs(ctx, "2026-12-01T10:00:00Z", []model.Job{job(head + cond)})
		if err != nil {
			t.Fatal(err)
		}
		id := ids[0]
		if err := st.ApplyExtraction(ctx, id, store.Patch{Summary: "s", Requirements: model.Requirements{ClassYears: "1. sınıf"},
			Evidence: []model.Evidence{{Field: "class_years", Quote: cond}}}, "2026-12-01T11:00:00Z"); err != nil {
			t.Fatal(err)
		}
		if c.pin {
			if err := st.SetUserField(ctx, id, "class_years", "1. sınıf"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := st.ApplyFetch(ctx, "acme", "2026-12-24T10:00:00Z", []model.Job{job(c.text)}); err != nil {
			t.Fatal(err)
		}
		rows, err := st.MatchRows(ctx, ids)
		if err != nil {
			t.Fatal(err)
		}
		j := rows[0].Job
		f := match.HardFilters(prof, j, now)
		got := false
		for _, x := range f.Failed {
			got = got || x.Filter == match.FilterClassYear
		}
		again, err := st.ExtractionTargets(ctx, model.JobFilter{}, false, 10)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s: excluded by class year = %v (want %v); requirement %q, status %q, offered for reading again: %v; failed %+v",
				c.name, got, c.want, j.Requirements.ClassYears, j.ExtractionStatus, len(again) > 0, f.Failed)
		}
	}
}

// R67B, all control rows: a job with notes and a state over a closing, a new
// board and a new title.
func TestBughuntR67BNotesSurvive(t *testing.T) {
	ctx := context.Background()
	mk := func(src model.ATS, sid, title string) model.Job {
		return model.Job{CanonicalKey: "acme|" + title + "|istanbul", Source: src, SourceID: sid, URL: "https://x/" + sid, Title: title, Company: "Acme", CompanySlug: "acme",
			City: "İstanbul", Country: "TR", Remote: model.RemoteUnknown, EmploymentType: model.EmploymentUnknown, DescriptionText: posting, RoleCategory: "other",
			Postings: []model.Posting{{Source: src, SourceID: sid, URL: "https://x/" + sid}}}
	}
	_, st := setup(t, &fakeLLM{})
	other := mk(model.ATSLever, "99", "chef")
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-01T10:00:00Z", []model.Job{mk(model.ATSLever, "1", "nurse"), other}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := st.DB().QueryRow(`SELECT id FROM jobs WHERE title = 'nurse'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveTracking(ctx, id, model.TrackingUpdate{Notes: "call Ayla"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, id, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name   string
		at     string
		jobs   []model.Job
		closed bool
	}{
		{"taken off", "2026-12-08T10:00:00Z", []model.Job{other}, true},
		{"back after the new year", "2027-01-05T10:00:00Z", []model.Job{mk(model.ATSLever, "1", "nurse"), other}, false},
		{"other board", "2027-01-12T10:00:00Z", []model.Job{mk(model.ATSGreenhouse, "g7", "nurse"), mk(model.ATSGreenhouse, "g99", "chef")}, false},
		{"other title", "2027-01-19T10:00:00Z", []model.Job{mk(model.ATSGreenhouse, "g7", "night nurse"), mk(model.ATSGreenhouse, "g99", "chef")}, false},
	} {
		if _, err := st.ApplyFetch(ctx, "acme", step.at, step.jobs); err != nil {
			t.Fatal(err)
		}
		j, err := st.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		tr, _ := st.GetTracking(ctx, id)
		if j.Closed != step.closed || tr.Notes != "call Ayla" || string(tr.State) != string(model.StateApplied) {
			t.Errorf("%s: title %q closed %v notes %q state %s", step.name, j.Title, j.Closed, tr.Notes, tr.State)
		}
		t.Logf("%s: title %q closed %v", step.name, j.Title, j.Closed)
	}
	var n int
	_ = st.DB().QueryRow(`SELECT COUNT(*) FROM jobs`).Scan(&n)
	if n != 2 {
		t.Errorf("%d jobs, want 2", n)
	}
}
