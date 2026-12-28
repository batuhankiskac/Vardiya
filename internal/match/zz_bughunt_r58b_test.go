package match

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func r58bCheckExists(ctx context.Context, e *env, id int64) (bool, error) {
	_, ids, err := UnscoredEligible(ctx, e.st, e.prof, now)
	if err != nil || slices.Contains(ids, id) {
		return err == nil, err
	}
	stale, err := e.st.StaleMatchIDs(ctx, true, 100)
	return slices.Contains(stale, id), err
}

// A job that was excluded, and whose reason to be excluded is gone, has to be
// looked at again: as unscored or as stale.
func TestR58BExcludedJobIsJudgedAgain(t *testing.T) {
	ctx := context.Background()
	job := func(edit func(*model.Job)) model.Job {
		j := r53bJob("Go Backend Developer Intern", "Go ve PostgreSQL ile servis geliştirecek stajyer arıyoruz, Go bilmek şart.")
		if edit != nil {
			edit(&j)
		}
		return j
	}
	past := func(j *model.Job) { j.DeadlineAt = model.FormatTime(now.AddDate(0, 0, -2)) }
	fetch := func(t *testing.T, e *env, j model.Job) int64 {
		t.Helper()
		ids, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j})
		if err != nil {
			t.Fatal(err)
		}
		return ids[0]
	}
	for _, c := range []struct {
		name   string
		first  func(*model.Job)
		change func(t *testing.T, e *env, id int64)
		want   bool
	}{
		{"control: nothing changed", past, func(*testing.T, *env, int64) {}, false},
		{"control: the same posting is fetched again", past, func(t *testing.T, e *env, _ int64) { fetch(t, e, job(past)) }, false},
		{"control: the profile changed", past, func(t *testing.T, e *env, _ int64) {
			_ = e.st.SetSetting(ctx, model.SettingProfileVersion, "other")
		}, true},
		{"the employer extends the deadline", past, func(t *testing.T, e *env, _ int64) {
			fetch(t, e, job(func(j *model.Job) { j.DeadlineAt = model.FormatTime(now.AddDate(0, 0, 20)) }))
		}, true},
		{"the user corrects the city", func(j *model.Job) { j.City, j.LocationText = "Ankara", "Ankara" }, func(t *testing.T, e *env, id int64) {
			if err := e.st.SetUserField(ctx, id, "city", "İstanbul"); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"the AI reads that it is no manager", func(j *model.Job) { j.Seniority = "manager" }, func(t *testing.T, e *env, id int64) {
			if err := e.st.ApplyExtraction(ctx, id, store.Patch{Seniority: "junior", Summary: "x"}, model.FormatTime(now.Add(time.Hour))); err != nil {
				t.Fatal(err)
			}
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			id := fetch(t, e, job(c.first))
			if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{id}}); err != nil {
				t.Fatal(err)
			}
			if j, _ := e.st.GetJob(ctx, id); j.MatchStatus != model.MatchFilteredOut {
				t.Fatalf("setup: status %q", j.MatchStatus)
			}
			c.change(t, e, id)
			if rows, _ := e.st.MatchRows(ctx, []int64{id}); c.want && c.name[:7] != "control" && !HardFilters(e.prof, rows[0].Job, now).Passed {
				t.Fatalf("setup: still excluded: %+v", HardFilters(e.prof, rows[0].Job, now).Failed)
			}
			got, err := r58bCheckExists(ctx, e, id)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				j, _ := e.st.GetJob(ctx, id)
				t.Errorf("looked at again = %v, want %v (status %q, stale %v)", got, c.want, j.MatchStatus, j.MatchStale)
			}
		})
	}
}

// The score of a posting whose text the employer rewrote is an old score.
func TestR58BScoreOfARewrittenPosting(t *testing.T) {
	ctx := context.Background()
	text := "Go ve PostgreSQL ile servis geliştirecek stajyer arıyoruz, Go bilmek şart."
	for _, c := range []struct {
		name, text string
		profile    bool
		want       bool
	}{
		{"control: the same text", text, false, false},
		{"control: another profile", text, true, true},
		{"another text", "Java ve Oracle ile servis geliştirecek stajyer arıyoruz, Java ve Fransızca bilmek şart.", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			up := func(s string) int64 {
				ids, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{r53bJob("Backend Developer Intern", s)})
				if err != nil {
					t.Fatal(err)
				}
				return ids[0]
			}
			id := up(text)
			if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{id}}); err != nil {
				t.Fatal(err)
			}
			up(c.text)
			if c.profile {
				_ = e.st.SetSetting(ctx, model.SettingProfileVersion, "other")
			}
			j, _ := e.st.GetJob(ctx, id)
			if j.MatchStatus != model.MatchRanked || j.DescriptionText != c.text {
				t.Fatalf("setup: %q %q", j.MatchStatus, j.DescriptionText)
			}
			_, stale, err := e.st.MatchCounts(ctx, true)
			if err != nil {
				t.Fatal(err)
			}
			if j.MatchStale != c.want || (stale == 1) != c.want {
				t.Errorf("score %v: stale %v, counted %d, want %v", j.MatchScore, j.MatchStale, stale, c.want)
			}
		})
	}
}

// The wanted place may be a whole country.
func TestR58BWantedPlaceIsACountry(t *testing.T) {
	for _, c := range []struct {
		want, home, city, country, loc string
		out                            bool
	}{
		{"Türkiye", "TR", "Ankara", "TR", "Ankara", false},
		{"Türkiye geneli", "TR", "Ankara", "TR", "Ankara", false},
		{"Tüm Türkiye", "TR", "Kayseri", "TR", "Kayseri", false},
		{"Almanya", "TR", "Berlin", "DE", "Berlin, Germany", false},
		{"Germany", "TR", "Berlin", "DE", "Berlin, Germany", false}, // control: the text has the word
		{"Germany", "TR", "Berlin", "DE", "Berlin", false},
		{"Türkiye", "TR", "Berlin", "DE", "Berlin, Germany", true}, // controls
		{"Almanya", "TR", "Ankara", "TR", "Ankara", true},
		{"Ankara", "TR", "Ankara", "TR", "Ankara", false},
		{"Ankara, Türkiye", "TR", "İzmir", "TR", "İzmir", true},
		{"Ankara, Türkiye", "TR", "Ankara", "TR", "Ankara", false},
	} {
		p := &profile.Profile{}
		p.Basics.Country, p.Preferences.Cities = c.home, []string{c.want}
		v, why := checkLocation(p, model.Job{City: c.city, Country: c.country, LocationText: c.loc})
		if (v == fail) != c.out {
			t.Errorf("wanted %q, job in %q (%s): excluded %v, want %v: %s", c.want, c.loc, c.country, v == fail, c.out, why)
		}
	}
}

func r58bClass(req string, year int) (verdict, string) {
	// year 4 graduates in 2027, year 1 in 2030
	p := &profile.Profile{Education: []profile.Education{{School: "Ege Üniversitesi", Degree: "Lisans", ClassYear: year, Start: "2023-09", End: time.Date(2031-year, 6, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")}}}
	return checkClassYear(p, model.Job{Requirements: model.Requirements{ClassYears: req}}, time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC))
}

// "Hariç" and "kadar" turn the named class years around.
func TestR58BClassYearsLeftOut(t *testing.T) {
	for _, c := range []struct {
		req  string
		year int
		out  bool
	}{
		{"1. sınıf öğrencileri hariç", 3, false},
		{"1. sınıf hariç tüm sınıflar", 2, false},
		{"son sınıf öğrencileri hariç", 2, false},
		{"en fazla 3. sınıf", 2, false},
		{"3. sınıfa kadar", 1, false},
		{"yüksek lisans öğrencileri de başvurabilir", 3, false},
		{"en fazla 3. sınıf", 3, false}, // controls
		{"en az 3. sınıf", 4, false},
		{"en az 3. sınıf", 2, true},
		{"3. sınıf", 2, true},
		{"son sınıf", 2, true},
		{"yüksek lisans", 3, true},
	} {
		if v, why := r58bClass(c.req, c.year); (v == fail) != c.out {
			t.Errorf("%q, student in year %d: excluded %v, want %v: %s", c.req, c.year, v == fail, c.out, why)
		}
	}
}

// A language the posting says it does not ask for excludes nobody.
func TestR58BLanguageNotNeeded(t *testing.T) {
	p := &profile.Profile{Languages: []profile.Language{{Language: "Türkçe", Level: "Ana dil"}, {Language: "İngilizce", Level: "B1"}}}
	for _, c := range []struct {
		req string
		out bool
	}{
		{"Almanca bilgisi gerekmez", false},
		{"Almanca bilgisi aranmamaktadır", false},
		{"Almanca (gerekli değil)", false},
		{"No German required", false},
		{"German not needed", false},
		{"German desired", false},
		{"German not required", false}, // controls
		{"Almanca (şart değil)", false},
		{"Almanca", true},
		{"Almanca gerekir", true},
		{"German required", true},
		{"İngilizce gerekmez, Almanca şart", true},
	} {
		if v, why := checkLanguages(p, model.Job{Requirements: model.Requirements{Languages: []string{c.req}}}); (v == fail) != c.out {
			t.Errorf("%q: excluded %v, want %v: %s", c.req, v == fail, c.out, why)
		}
	}
}

// The inbox ("Fits me") follows the same rule for the wanted places.
func TestR58BCountryInInboxFilter(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	ids, _, err := e.st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{r53bJob("Hemşire", "Hemşire aranıyor.")})
	if err != nil {
		t.Fatal(err)
	}
	for want, found := range map[string]bool{"Türkiye": true, "İstanbul": true, "İzmir": false} {
		got, err := e.st.JobIDs(ctx, model.JobFilter{Places: []string{want, store.PlaceUnknown}}, 100)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(got, ids[0]) != found {
			t.Errorf("wanted %q: job in İstanbul shown %v, want %v", want, !found, found)
		}
	}
}
