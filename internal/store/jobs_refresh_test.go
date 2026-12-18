package store

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// A listing-only refresh of a feed source carries empty description and no
// hints; it must not erase detail or JSON-LD provenance already stored.
func TestUpsertListingRefreshPreservesDetail(t *testing.T) {
	s := openTest(t)
	detailed := job("Acme", "Backend Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "1")
	detailed.Source = model.ATSSecretCV
	detailed.Postings[0].Source = model.ATSSecretCV
	detailed.DescriptionHTML = "<p>Detailed needleword description</p>"
	detailed.DescriptionText = "Detailed needleword description"
	detailed.PostedAt = "2026-12-01T00:00:00Z"
	detailed.DeadlineAt = "2026-12-31T20:59:59Z"
	detailed.FieldSrc = map[string]string{
		"employment_type": SrcJSONLD,
		"city":            SrcJSONLD,
		"country":         SrcJSONLD,
		"deadline":        SrcJSONLD,
		"posted_at":       SrcJSONLD,
	}
	ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{detailed})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpsertJobs(ctx, "2026-12-02T00:00:00Z", []model.Job{detailed}); err != nil {
		t.Fatal(err)
	}

	listing := detailed
	listing.DescriptionHTML, listing.DescriptionText = "", ""
	listing.PostedAt, listing.DeadlineAt = "", ""
	listing.EmploymentType, listing.Remote = model.EmploymentUnknown, model.RemoteUnknown
	listing.City, listing.Country = "", ""
	listing.FieldSrc = map[string]string{}
	if _, _, err := s.UpsertJobs(ctx, "2026-12-03T00:00:00Z", []model.Job{listing}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetJob(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if got.DescriptionHTML != detailed.DescriptionHTML || got.DescriptionText != detailed.DescriptionText {
		t.Errorf("description erased by listing refresh: html=%q text=%q", got.DescriptionHTML, got.DescriptionText)
	}
	if got.PostedAt != detailed.PostedAt || got.DeadlineAt != detailed.DeadlineAt {
		t.Errorf("detail dates erased: posted=%q deadline=%q", got.PostedAt, got.DeadlineAt)
	}
	if got.EmploymentType != model.EmploymentInternship || got.Remote != model.RemoteOnsite {
		t.Errorf("hints erased: employment=%q remote=%q", got.EmploymentType, got.Remote)
	}
	if got.City != "İstanbul" || got.Country != "TR" {
		t.Errorf("place erased: city=%q country=%q", got.City, got.Country)
	}
	for field := range detailed.FieldSrc {
		if got.FieldSrc[field] != SrcJSONLD {
			t.Errorf("field_src[%s] = %q, want jsonld (all: %v)", field, got.FieldSrc[field], got.FieldSrc)
		}
	}
	var fts string
	if err := s.DB().QueryRow(`SELECT description_text FROM jobs_fts WHERE rowid = ?`, ids[0]).Scan(&fts); err != nil {
		t.Fatalf("fts row: %v", err)
	}
	if !strings.Contains(fts, "needleword") {
		t.Errorf("FTS lost preserved description: %q", fts)
	}

	// A fresh non-empty description still updates both the row and its index.
	updated := listing
	updated.DescriptionHTML = "<p>Fresh updated description</p>"
	updated.DescriptionText = "Fresh updated description"
	if _, _, err := s.UpsertJobs(ctx, "2026-12-04T00:00:00Z", []model.Job{updated}); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetJob(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if got.DescriptionHTML != updated.DescriptionHTML || got.DescriptionText != updated.DescriptionText {
		t.Errorf("new description not applied: html=%q text=%q", got.DescriptionHTML, got.DescriptionText)
	}
	if err := s.DB().QueryRow(`SELECT description_text FROM jobs_fts WHERE rowid = ?`, ids[0]).Scan(&fts); err != nil {
		t.Fatalf("fts row: %v", err)
	}
	if !strings.Contains(fts, "fresh updated") {
		t.Errorf("FTS not updated with new description: %q", fts)
	}
	if got.DeadlineAt != detailed.DeadlineAt {
		t.Errorf("deadline lost on description update: %q", got.DeadlineAt)
	}
}
