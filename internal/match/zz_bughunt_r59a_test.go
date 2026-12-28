package match

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A job that is still excluded must stay marked as excluded, or be marked again by
// the next run. Its mark was taken away, and no run looks at an excluded job.
func TestR59AStillExcludedJobLosesItsMark(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		change func(t *testing.T, e *env, id int64, j model.Job)
	}{
		{"control: nothing changed", func(*testing.T, *env, int64, model.Job) {}},
		{"control: the same posting is fetched again", func(t *testing.T, e *env, _ int64, j model.Job) {
			if _, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j}); err != nil {
				t.Fatal(err)
			}
		}},
		{"the board moves the deadline by a day", func(t *testing.T, e *env, _ int64, j model.Job) {
			j.DeadlineAt = model.FormatTime(now.AddDate(0, 0, 21))
			if _, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j}); err != nil {
				t.Fatal(err)
			}
		}},
		{"the update to this version (migration 1250)", func(t *testing.T, e *env, _ int64, _ model.Job) {
			if _, err := e.st.DB().ExecContext(ctx, `UPDATE jobs SET match_profile = '' WHERE match_status = 'filtered_out'`); err != nil {
				t.Fatal(err)
			}
		}},
		{"the user corrects the language of the posting", func(t *testing.T, e *env, id int64, _ model.Job) {
			if err := e.st.SetUserField(ctx, id, "language", "en"); err != nil {
				t.Fatal(err)
			}
		}},
		{"the user writes down a deadline", func(t *testing.T, e *env, id int64, _ model.Job) {
			if err := e.st.SaveTracking(ctx, id, model.TrackingUpdate{DeadlineAt: model.FormatTime(now.AddDate(0, 0, 10))}); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			j := r53bJob("Go Backend Developer Intern", "Go ve PostgreSQL ile servis geliştirecek stajyer arıyoruz, Go bilmek şart.")
			j.City, j.LocationText, j.DeadlineAt = "Ankara", "Ankara", model.FormatTime(now.AddDate(0, 0, 20))
			ids, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j})
			if err != nil {
				t.Fatal(err)
			}
			id := ids[0]
			if _, err := e.eng.Execute(ctx, RunRequest{IDs: ids}); err != nil {
				t.Fatal(err)
			}
			if got, _ := e.st.GetJob(ctx, id); got.MatchStatus != model.MatchFilteredOut {
				t.Fatalf("setup: status %q", got.MatchStatus)
			}
			c.change(t, e, id, j)
			rows, _ := e.st.MatchRows(ctx, ids)
			if HardFilters(e.prof, rows[0].Job, now).Passed {
				t.Fatal("setup: no longer excluded")
			}
			// What the two buttons run: "score the unscored" and "match again".
			_, unscored, err := UnscoredEligible(ctx, e.st, e.prof, now)
			if err != nil {
				t.Fatal(err)
			}
			stale, err := e.st.StaleMatchIDs(ctx, true, 100)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.eng.Execute(ctx, RunRequest{IDs: append(unscored, stale...)}); err != nil {
				t.Fatal(err)
			}
			list, err := e.st.JobIDs(ctx, model.JobFilter{HideFilteredOut: true}, 100)
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range list {
				if x == id {
					got, _ := e.st.GetJob(ctx, id)
					t.Errorf("a job in Ankara is in the list without the excluded ones (status %q)", got.MatchStatus)
				}
			}
		})
	}
}

// A remark in brackets says who may not apply; the years beside it still count.
func TestR59AClassYearsBesideAnException(t *testing.T) {
	for _, c := range []struct {
		req   string
		years []int // nil: not readable
	}{
		{"3. ve 4. sınıf öğrencileri", []int{3, 4}}, // control
		{"1. sınıf öğrencileri hariç", nil},         // control
		{"3. ve 4. sınıf öğrencileri (hazırlık hariç)", []int{3, 4}},
		{"3. veya 4. sınıf öğrencisi, askerlikle ilişiği olmayan", []int{3, 4}},
		{"Yurt içinde veya yurt dışında okuyan 3. ve 4. sınıf öğrencileri", []int{3, 4}},
	} {
		years, _, _, ok := ParseClassYears(c.req)
		good := ok == (c.years != nil) && len(years) == len(c.years)
		for _, y := range c.years {
			good = good && years[y]
		}
		if !good {
			t.Errorf("%q: years %v, readable %v, want %v", c.req, years, ok, c.years)
		}
	}
}

// What is not needed is the certificate, not the language.
func TestR59ALanguageWithoutCertificate(t *testing.T) {
	p := profile.New()
	p.Languages = []profile.Language{{ID: "lang.en", Language: "İngilizce", Level: "C1"}}
	for _, c := range []struct {
		req  string
		want verdict
	}{
		{"Almanca (C1)", fail},           // control
		{"İngilizce (B2)", pass},         // control
		{"Almanca gerekmez", unknown},    // control
		{"No German required", unknown},  // control
		{"German not required", unknown}, // control
		{"Almanca C1 (sertifika gerekmez)", fail},
		{"Almanca B2 (belge aranmaz)", fail},
		{"German C1 (no certificate required)", fail},
	} {
		if got, why := checkLanguages(p, model.Job{Requirements: model.Requirements{Languages: []string{c.req}}}); got != c.want {
			t.Errorf("%q: verdict %v (%s), want %v", c.req, got, why, c.want)
		}
	}
}

// Scotland is a part of the United Kingdom, not all of it.
func TestR59APartOfACountry(t *testing.T) {
	london := model.Job{City: "London", Country: "GB", LocationText: "London, UK", Remote: model.RemoteOnsite}
	limassol := model.Job{City: "Limassol", Country: "CY", LocationText: "Limassol, Cyprus", Remote: model.RemoteOnsite}
	for _, c := range []struct {
		place string
		job   model.Job
		want  verdict
	}{
		{"United Kingdom", london, pass}, // control
		{"Kıbrıs", limassol, pass},       // control
		{"Almanya", london, fail},        // control
		{"Scotland", model.Job{City: "Livingston", Country: "GB", LocationText: "Livingston, Scotland", Remote: model.RemoteOnsite}, pass}, // control
		{"Scotland", london, fail},
		{"Wales", london, fail},
		{"KKTC", limassol, fail},
	} {
		p := profile.New()
		p.Preferences.Cities = []string{c.place}
		if got, why := checkLocation(p, c.job); got != c.want {
			t.Errorf("wanted %s, job in %s: verdict %v (%s), want %v", c.place, c.job.City, got, why, c.want)
		}
	}
}

// A rewritten posting makes its score an old one; the only words for that are "Profile changed".
func TestR59ARewrittenIsMarkedAsProfileChange(t *testing.T) {
	ctx := context.Background()
	const text = "Go ve PostgreSQL ile servis geliştirecek stajyer arıyoruz, Go bilmek şart."
	for _, c := range []struct{ name, text string }{
		{"control: the same text", text},
		{"rewritten", "Java ve Spring ile bankacılık uygulaması geliştirecek stajyer arıyoruz, Kotlin bilmek avantajdır."},
	} {
		e := newEnv(t)
		j := r53bJob("Go Backend Developer Intern", text)
		ids, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.eng.Execute(ctx, RunRequest{IDs: ids}); err != nil {
			t.Fatal(err)
		}
		j.DescriptionText = c.text
		if _, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j}); err != nil {
			t.Fatal(err)
		}
		_, stale, _ := e.st.MatchCounts(ctx, true)
		got, _ := e.st.GetJob(ctx, ids[0])
		// Passes: it ties the state in the database to the UI test round59a.spec.ts.
		if want := c.text != text; got.MatchStatus != model.MatchRanked || got.MatchStale != want || (stale == 1) != want {
			t.Errorf("%s: status %q, stale %v, counted as \"Profile changed\": %d", c.name, got.MatchStatus, got.MatchStale, stale)
		}
	}
}
