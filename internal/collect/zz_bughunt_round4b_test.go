package collect

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A row stored under the old key ("c developer") keeps its state when the job
// is fetched again, and only the job with the same title takes it over.
func TestBughuntCO4LegacyKey(t *testing.T) {
	co := model.Company{Slug: "ornek", Name: "Ornek", ATS: model.ATSLever, Board: "ornek"}
	src := &bhSource{ats: model.ATSLever, jobs: []sources.RawJob{{SourceID: "1", Title: "C# Developer", URL: "https://example.com/1", LocationText: "Ankara"}}}
	st, c := bhSetup(t, co, src)
	bhFetch(t, c, "ornek")
	ctx := context.Background()
	if _, err := st.DB().ExecContext(ctx, `UPDATE jobs SET canonical_key = 'ornek|c developer|ankara', user_state = 'saved'`); err != nil {
		t.Fatal(err)
	}
	src.jobs = append([]sources.RawJob{{SourceID: "2", Title: "C++ Developer", URL: "https://example.com/2", LocationText: "Ankara"}}, src.jobs...)
	bhFetch(t, c, "ornek")
	bhFetch(t, c, "ornek")
	var titles string
	if err := st.DB().QueryRowContext(ctx, `SELECT group_concat(title || ':' || user_state || ':' || closed, ', ') FROM (SELECT * FROM jobs ORDER BY title)`).Scan(&titles); err != nil {
		t.Fatal(err)
	}
	if titles != "C# Developer:saved:0, C++ Developer:new:0" {
		t.Errorf("jobs = %s", titles)
	}
}

func TestBughuntCO4Keys(t *testing.T) {
	for title, want := range map[string]string{
		"C++/C# Developer": "c++ c# developer", "R+D Engineer": "r d engineer", "Role #12": "role 12",
		"Data - Engineer (Remote)": "data engineer remote", "C++": "c++", "+ Plus": "plus",
	} {
		if got := strings.Split(CanonicalKey("x", title, ""), "|")[1]; got != want {
			t.Errorf("title key of %q = %q, want %q", title, got, want)
		}
	}
}

func TestBughuntCO5Remote(t *testing.T) {
	for _, x := range [][2]string{{"Engineer", "Distributed"}, {"Engineer", "Remote - EU"}, {"Remote Sensing Analyst", "Remote"}, {"Uzaktan Destek Uzmanı", ""}} {
		if got := contract.ClassifyRemote(x[0], x[1], ""); got != model.RemoteRemote {
			t.Errorf("contract.ClassifyRemote(%q, %q) = %s, want remote", x[0], x[1], got)
		}
	}
}
