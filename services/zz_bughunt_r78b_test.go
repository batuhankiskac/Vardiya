package services

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/qualityscan"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r78Board struct{ jobs []sources.RawJob }

func (b *r78Board) ATS() model.ATS { return model.ATSGreenhouse }
func (b *r78Board) Fetch(context.Context, sources.Doer, sources.Request) (sources.Result, error) {
	return sources.Result{Jobs: b.jobs}, nil
}

// A shipped company that is read for Türkiye only may be added as a whole. Its openings in
// Türkiye are then on both lists, and must still be one job each.
func TestR78BWholeBoardOfAListedCompany(t *testing.T) {
	ctx := t.Context()
	post := func(id, title, loc string) sources.RawJob {
		return sources.RawJob{SourceID: id, Title: title, LocationText: loc, URL: "https://boards.example/binance/" + id, DescriptionHTML: "<p>We look for a " + title + " with five years of work.</p>"}
	}
	jobs := []sources.RawJob{post("1", "Accountant", "Istanbul, Turkey"), post("2", "Lawyer", "Paris, France")}
	for _, c := range []struct {
		name      string
		countries []string
		add       bool
		want      int
	}{
		{"control: only the shipped one", []string{"TR"}, false, 1},
		{"control: a shipped one without a filter cannot be added", nil, true, 2},
		{"shipped for Türkiye, added as a whole", []string{"TR"}, true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if err := st.SyncCompanies(ctx, []model.Company{{Slug: "binance", Name: "Binance", ATS: model.ATSGreenhouse, Board: "binance", Countries: c.countries}}); err != nil {
				t.Fatal(err)
			}
			col := collect.New(st, sources.Registry{model.ATSGreenhouse: &r78Board{jobs}}, collect.Options{})
			s := NewSourceService(st, col, nil)
			if _, err := col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
			if c.add {
				_, _ = s.AddCompany(ctx, "Binance", model.ATSGreenhouse, "binance", "")
			}
			if _, err := col.FetchAll(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := qualityscan.Run(ctx, st, time.Now()); err != nil {
				t.Fatal(err)
			}
			l, err := st.ListJobs(ctx, model.JobFilter{}, model.Page{})
			if err != nil {
				t.Fatal(err)
			}
			if l.Total != c.want {
				t.Errorf("%d jobs, want %d", l.Total, c.want)
				for _, j := range l.Items {
					t.Logf("%d %s, %s (%s) flags %v", j.ID, j.Title, j.City, j.Company, j.Flags)
				}
			}
		})
	}
}
