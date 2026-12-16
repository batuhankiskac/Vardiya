package store

import (
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestApplicationsCRUD(t *testing.T) {
	s := openTest(t)
	if _, err := s.ApplyFetch(ctx, "Acme", "2026-12-16T10:00:00Z", []model.Job{job("Acme", "Go Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "1")}); err != nil {
		t.Fatal(err)
	}
	ids, _ := s.JobIDs(ctx, model.JobFilter{}, 10)
	if len(ids) != 1 {
		t.Fatal("no job")
	}
	if _, err := s.GetApplication(ctx, ids[0]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	r, err := s.SaveApplication(ctx, model.ApplicationRow{JobID: ids[0], Lang: "tr", Selection: `{"factIds":["a"]}`, Bullets: `[]`, Letter: `{}`, Answers: `[]`})
	if err != nil || r.ID == 0 || r.Status != "draft" || r.CreatedAt == "" {
		t.Fatalf("save: %+v %v", r, err)
	}
	r.Status, r.Letter = "ready", `{"text":"x"}`
	r2, err := s.SaveApplication(ctx, r)
	if err != nil || r2.ID != r.ID || r2.Status != "ready" || r2.Letter != `{"text":"x"}` {
		t.Fatalf("upsert must keep the row: %+v %v", r2, err)
	}
	list, err := s.ListApplications(ctx)
	if err != nil || len(list) != 1 || list[0].Company != "Acme" || list[0].Title != "Go Intern" {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err := s.DeleteApplication(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetApplication(ctx, ids[0]); !errors.Is(err, ErrNotFound) {
		t.Fatal("not deleted")
	}
}
