// file: internal/match/zz_bughunt_r60a_test.go
package match

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The bracket is dropped whole when it names a certificate, with the word in it
// that says the language is only an advantage.
func TestR60AOptionalLanguageWithACertificateInTheBracket(t *testing.T) {
	p := profile.New()
	p.Languages = []profile.Language{{ID: "lang.en", Language: "İngilizce", Level: "C1"}}
	for _, c := range []struct {
		req  string
		want verdict
	}{
		{"Almanca C1 (sertifika gerekmez)", fail}, // control
		{"Almanca (tercihen)", unknown},           // control
		{"German (nice to have)", unknown},        // control
		{"Almanca (tercihen, belge şart değil)", unknown},
		{"Almanca (zorunlu değil, belge istenmez)", unknown},
		{"German (nice to have, certificate not required)", unknown},
		{"German (a plus; no certificate needed)", unknown},
	} {
		if got, why := checkLanguages(p, model.Job{Requirements: model.Requirements{Languages: []string{c.req}}}); got != c.want {
			t.Errorf("%q: verdict %v (%s), want %v", c.req, got, why, c.want)
		}
	}
}

// The part with the exception also says who may apply. Without it, what is left
// ("yüksek lisans öğrencileri", "tercihen son sınıf") excludes them.
func TestR60AExceptionBesideWhoMayApply(t *testing.T) {
	for _, c := range []struct {
		req  string
		want verdict
	}{
		{"3. ve 4. sınıf öğrencileri (hazırlık hariç)", fail},               // control
		{"3. veya 4. sınıf öğrencisi, askerlikle ilişiği olmayan", fail},    // control
		{"Tüm lisans öğrencileri, yüksek lisans öğrencileri", unknown},      // control
		{"Hazırlık hariç tüm lisans ve yüksek lisans öğrencileri", unknown}, // control
		{"Hazırlık hariç tüm lisans öğrencileri, yüksek lisans öğrencileri", unknown},
		{"Undergraduates except freshmen, master's students", unknown},
		{"Hazırlık hariç tüm sınıflar, tercihen 3. ve 4. sınıf", unknown},
		{"Hazırlık sınıfı hariç tüm üniversite öğrencileri, tercihen son sınıf", unknown},
	} {
		if got, why := r58bClass(c.req, 2); got != c.want {
			t.Errorf("%q, a student of year 2: verdict %v (%s), want %v", c.req, got, why, c.want)
		}
	}
}

// Glasgow is in Scotland and Girne in the KKTC: a posting that writes the country
// only must not be excluded for whoever wants to work there.
func TestR60ACityOfAWantedPartOfACountry(t *testing.T) {
	for _, c := range []struct {
		place, city, cc, loc string
		excluded             bool
	}{
		{"Scotland", "Livingston", "GB", "Livingston, Scotland", false}, // control
		{"Scotland", "London", "GB", "London, UK", true},                // control
		{"United Kingdom", "Glasgow", "GB", "Glasgow, UK", false},       // control
		{"KKTC", "Limassol", "CY", "Limassol, Cyprus", true},            // control
		{"Scotland", "Edinburgh", "GB", "Edinburgh, United Kingdom", false},
		{"Scotland", "Glasgow", "GB", "Glasgow, UK", false},
		{"Wales", "Cardiff", "GB", "Cardiff, UK", false},
		{"Northern Ireland", "Belfast", "GB", "Belfast, United Kingdom", false},
		{"KKTC", "Lefkoşa", "CY", "Lefkoşa", false},
		{"KKTC", "Girne", "CY", "Girne, Kıbrıs", false},
	} {
		p := profile.New()
		p.Preferences.Cities = []string{c.place}
		j := model.Job{City: c.city, Country: c.cc, LocationText: c.loc, Remote: model.RemoteOnsite}
		if got, why := checkLocation(p, j); (got == fail) != c.excluded {
			t.Errorf("wanted %s, job in %q: verdict %v (%s), want excluded %v", c.place, c.loc, got, why, c.excluded)
		}
	}
}

// The AI read, or a refresh, takes the reason of an exclusion away. Nothing in the
// inbox settles the doubt: the job stays "Filtered out", hidden, and is not
// counted as out of date either, until the Today screen is opened.
func TestR60ADoubtIsNotSettledForTheInbox(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		change func(t *testing.T, e *env, id int64, j model.Job)
		shown  bool
	}{
		{"control: nothing changes", func(*testing.T, *env, int64, model.Job) {}, false},
		{"control: the Today screen is opened", func(t *testing.T, e *env, id int64, j model.Job) {
			j.DeadlineAt = model.FormatTime(now.AddDate(0, 0, 20))
			if _, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := Unscored(ctx, e.st, e.prof, 50, false, now); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"the board extends the deadline", func(t *testing.T, e *env, id int64, j model.Job) {
			j.DeadlineAt = model.FormatTime(now.AddDate(0, 0, 20))
			if _, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j}); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"the AI reads the posting again and takes a language back", func(t *testing.T, e *env, id int64, j model.Job) {
			j.DeadlineAt = model.FormatTime(now.AddDate(0, 0, 20))
			if _, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j}); err != nil {
				t.Fatal(err)
			}
			for _, langs := range [][]string{{"Japonca C1"}, nil} {
				if err := e.st.ApplyExtraction(ctx, id, store.Patch{Requirements: model.Requirements{Languages: langs}}, model.FormatTime(now)); err != nil {
					t.Fatal(err)
				}
				if langs == nil {
					break
				}
				if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{id}}); err != nil {
					t.Fatal(err)
				}
				if got, _ := e.st.GetJob(ctx, id); got.MatchStatus != model.MatchFilteredOut {
					t.Fatalf("setup: status %q", got.MatchStatus)
				}
			}
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			j := r53bJob("Go Backend Developer Intern", "Go ve PostgreSQL ile servis geliştirecek stajyer arıyoruz, Go bilmek şart.")
			j.DeadlineAt = model.FormatTime(now.AddDate(0, 0, -3))
			ids, _, err := e.st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{j})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.eng.Execute(ctx, RunRequest{IDs: ids}); err != nil {
				t.Fatal(err)
			}
			if got, _ := e.st.GetJob(ctx, ids[0]); got.MatchStatus != model.MatchFilteredOut {
				t.Fatalf("setup: status %q", got.MatchStatus)
			}
			c.change(t, e, ids[0], j)
			rows, _ := e.st.MatchRows(ctx, ids)
			if passed := HardFilters(e.prof, rows[0].Job, now).Passed; passed != c.shown {
				t.Fatalf("setup: passes the filters %v", passed)
			}
			list, err := e.st.JobIDs(ctx, model.JobFilter{HideFilteredOut: true}, 100)
			if err != nil {
				t.Fatal(err)
			}
			stale, _ := e.st.StaleMatchIDs(ctx, true, 100)
			in := func(l []int64) bool {
				for _, x := range l {
					if x == ids[0] {
						return true
					}
				}
				return false
			}
			if got := in(list) || in(stale); got != c.shown {
				g, _ := e.st.GetJob(ctx, ids[0])
				t.Errorf("shown in the inbox or offered by \"match again\": %v, want %v (status %q, stale %v)", got, c.shown, g.MatchStatus, g.MatchStale)
			}
		})
	}
}
