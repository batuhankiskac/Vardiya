package store

import (
	"slices"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The place filter of the inbox finds what the hard filter lets through.
func TestR61PartOfACountryInTheInbox(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, p := range [][3]string{{"Glasgow", "GB", "Glasgow, UK"}, {"Perth", "GB", "Perth, UK"}, {"London", "GB", "London, UK"},
		{"Aberdeen", "US", "Aberdeen, South Dakota, US"}, {"Girne", "CY", "Girne, Kıbrıs"}, {"Aksaray", "TR", "Güzelyurt, Aksaray"}} {
		j := model.Job{CanonicalKey: p[2], Source: model.ATSLever, SourceID: p[2], Title: p[0], Company: "Acme", CompanySlug: "acme", City: p[0], Country: p[1], LocationText: p[2],
			Remote: model.RemoteOnsite, EmploymentType: model.EmploymentUnknown}
		if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
	}
	for place, want := range map[string][]string{
		"Scotland":      {"Glasgow", "Perth"},
		"İskoçya":       {"Glasgow", "Perth"},
		"Kuzey Kıbrıs":  {"Girne"},
		"Glasgow":       {"Glasgow"},
		"Lefkoşa, KKTC": nil,
	} {
		page, err := s.ListJobs(ctx, model.JobFilter{Places: []string{place}}, model.Page{Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, j := range page.Items {
			got = append(got, j.Title)
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", place, got, want)
		}
	}
}
