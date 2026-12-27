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

// The user applied to a job found on a feed and then adds the employer's own board.
func TestBughuntR47FeedJobKeepsStateWhenBoardIsAdded(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	feedCo := model.Company{Slug: "remoteok", Name: "RemoteOK", ATS: model.ATSRemoteOK, Board: "feed"}
	if err := st.SyncCompanies(ctx, []model.Company{feedCo}); err != nil {
		t.Fatal(err)
	}
	reg := sources.Registry{
		model.ATSRemoteOK: &fakeFeed{ats: model.ATSRemoteOK, jobs: []sources.RawJob{{SourceID: "1", URL: "https://remoteok.com/1",
			Title: "Backend Engineer", Company: "Acme Robotics", LocationText: "Remote", RemoteHint: model.RemoteRemote}}},
		model.ATSLever: &fakeFeed{ats: model.ATSLever, jobs: []sources.RawJob{{SourceID: "a1", URL: "https://jobs.lever.co/acmerobotics/a1",
			Title: "Backend Engineer", LocationText: "Remote", RemoteHint: model.RemoteRemote}}},
	}
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	c := New(st, reg, Options{Client: http.DefaultClient, Now: func() time.Time { return now }})
	run := func(f func() (model.FetchProgress, error)) {
		t.Helper()
		now = now.Add(time.Hour)
		if p, err := f(); err != nil || p.Failed != 0 {
			t.Fatalf("%+v %v", p, err)
		}
	}
	all := func() (model.FetchProgress, error) { return c.FetchAll(ctx) }
	run(all)
	ids, err := st.JobIDs(ctx, model.JobFilter{}, 10)
	if err != nil || len(ids) != 1 {
		t.Fatalf("%v %v", ids, err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StateApplied); err != nil {
		t.Fatal(err)
	}
	// What "Şirket ekle" stores for the board "acmerobotics".
	if err := st.AddUserCompany(ctx, model.Company{Slug: "acmerobotics", Name: "Acme Robotics", ATS: model.ATSLever, Board: "acmerobotics"}); err != nil {
		t.Fatal(err)
	}
	run(func() (model.FetchProgress, error) { return c.FetchCompanies(ctx, "acmerobotics") })
	run(all) // both the feed and the board still list the opening
	j, err := st.GetJob(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if j.Closed {
		t.Errorf("the job the user applied to is closed although both sources list it")
	}
}

func TestBughuntR47CountryNames(t *testing.T) {
	for loc, want := range map[string]string{
		"Remote · U.S.":           "US", // testdata/remoteok_api.json
		"Remote · Philippines":    "PH",
		"Manila, Philippines":     "PH",
		"Karachi, Pakistan":       "PK",
		"Bangkok, Thailand":       "TH",
		"Bogotá, Colombia":        "CO",
		"Cape Town, South Africa": "ZA",
		"Kuala Lumpur, Malaysia":  "MY",
	} {
		j := Normalize(model.Company{Slug: "x", Name: "X", ATS: model.ATSGreenhouse}, sources.RawJob{SourceID: "1", Title: "Accountant", LocationText: loc})
		if j.Country != want {
			t.Errorf("%q: country %q, want %q", loc, j.Country, want)
		}
	}
}

func TestBughuntR47HybridIsAField(t *testing.T) {
	co := model.Company{Slug: "x", Name: "X", ATS: model.ATSGreenhouse}
	for _, title := range []string{"Hybrid Cloud Engineer", "Hybrid Mobile App Developer"} {
		if j := Normalize(co, sources.RawJob{SourceID: "1", Title: title, LocationText: "Remote - Turkey"}); j.Remote != model.RemoteRemote {
			t.Errorf("%s, Remote - Turkey: %q", title, j.Remote)
		}
		if j := Normalize(co, sources.RawJob{SourceID: "1", Title: title, LocationText: "Ankara, Turkey"}); j.Remote != model.RemoteUnknown {
			t.Errorf("%s, Ankara: %q", title, j.Remote)
		}
	}
	// Must stay hybrid.
	for _, title := range []string{"Accountant (Hybrid)", "Hybrid - Accountant", "Muhasebe Uzmanı - Hibrit"} {
		if j := Normalize(co, sources.RawJob{SourceID: "1", Title: title, LocationText: "Ankara, Turkey"}); j.Remote != model.RemoteHybrid {
			t.Errorf("%s: %q", title, j.Remote)
		}
	}
}
