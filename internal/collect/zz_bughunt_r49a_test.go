// file: internal/collect/zz_bughunt_r49a_test.go
package collect

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The user applied to a job found on a platform and then adds the employer's own board.
func TestR49YouthallJobIsFoundByTheNewBoard(t *testing.T) {
	for _, from := range []struct {
		ats model.ATS
		co  model.Company
	}{
		{model.ATSRemoteOK, model.Company{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK}},           // control
		{model.ATSYouthall, model.Company{Slug: "acme-robotics", Name: "Acme Robotics", ATS: model.ATSYouthall}}, // as youthall.companyFor
	} {
		t.Run(string(from.ats), func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			ctx := context.Background()
			now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
			job := Normalize(from.co, sources.RawJob{SourceID: "1", URL: "https://example.com/1", Title: "Backend Engineer", Company: "Acme Robotics", LocationText: "İstanbul"})
			ids, _, err := st.UpsertJobs(ctx, model.FormatTime(now), []model.Job{job})
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetUserState(ctx, ids[0], model.StateApplied); err != nil {
				t.Fatal(err)
			}
			if err := st.AddUserCompany(ctx, model.Company{Slug: "acmerobotics", Name: "Acme Robotics", ATS: model.ATSLever, Board: "acmerobotics"}); err != nil {
				t.Fatal(err)
			}
			reg := sources.Registry{model.ATSLever: &fakeFeed{ats: model.ATSLever, jobs: []sources.RawJob{{SourceID: "a1",
				URL: "https://jobs.lever.co/acmerobotics/a1", Title: "Backend Engineer", LocationText: "İstanbul"}}}}
			c := New(st, reg, Options{Client: http.DefaultClient, Now: func() time.Time { return now.Add(time.Hour) }})
			if p, err := c.FetchCompanies(ctx, "acmerobotics"); err != nil || p.Failed != 0 {
				t.Fatalf("%+v %v", p, err)
			}
			all, err := st.JobIDs(ctx, model.JobFilter{}, 10)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 1 {
				t.Errorf("%d rows; the opening the user applied to is in the inbox again as a new job", len(all))
			}
		})
	}
}

// A source limited to Turkey keeps an opening that names Turkey first.
func TestR49CountryListWithTheUSA(t *testing.T) {
	co := model.Company{Slug: "x", Name: "X", ATS: model.ATSGreenhouse}
	for loc, want := range map[string]bool{
		"Turkey, Romania, Poland":               true,  // control
		"Turkey, United States":                 true,  // control
		"Lebanon, New Hampshire, United States": false, // control
		"Turkey, Romania, United States":        true,
		"Remote - Turkey, Poland, US":           true,
	} {
		if got := inCountries([]string{"TR"}, Normalize(co, sources.RawJob{SourceID: "1", Title: "Accountant", LocationText: loc})); got != want {
			t.Errorf("%q kept by a source for Turkey: %v, want %v", loc, got, want)
		}
	}
}
