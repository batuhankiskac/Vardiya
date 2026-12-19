package store

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestMergeExtractionRules(t *testing.T) {
	base := func() model.Job {
		return model.Job{EmploymentType: model.EmploymentUnknown, Remote: model.RemoteUnknown, RoleCategory: "other", FieldSrc: map[string]string{}}
	}
	t.Run("fills unknown fields and marks llm", func(t *testing.T) {
		j, src := MergeExtraction(base(), Patch{EmploymentType: model.EmploymentInternship, Remote: model.RemoteHybrid, City: "Ankara", Country: "TR", DeadlineAt: "2026-12-31T20:59:59Z", RoleCategory: "software", Seniority: "intern", Language: "tr", Summary: "s"})
		if j.EmploymentType != model.EmploymentInternship || j.Remote != model.RemoteHybrid || j.City != "Ankara" || j.RoleCategory != "software" || j.DeadlineAt == "" {
			t.Errorf("job = %+v", j)
		}
		for _, f := range []string{"employment_type", "remote", "city", "country", "deadline", "role_category", "seniority", "language"} {
			if src[f] != SrcLLM {
				t.Errorf("src[%s] = %q", f, src[f])
			}
		}
	})
	t.Run("unknown never overwrites", func(t *testing.T) {
		in := base()
		in.EmploymentType, in.Remote, in.City = model.EmploymentFullTime, model.RemoteRemote, "Berlin"
		j, src := MergeExtraction(in, Patch{EmploymentType: model.EmploymentUnknown, Remote: model.RemoteUnknown, City: ""})
		if j.EmploymentType != model.EmploymentFullTime || j.Remote != model.RemoteRemote || j.City != "Berlin" || len(src) != 0 {
			t.Errorf("job=%+v src=%v", j, src)
		}
	})
	t.Run("user and jsonld win", func(t *testing.T) {
		in := base()
		in.City, in.EmploymentType, in.DeadlineAt = "İzmir", model.EmploymentFullTime, "2026-12-01T00:00:00Z"
		in.FieldSrc = map[string]string{"city": SrcUser, "employment_type": SrcJSONLD, "deadline": SrcJSONLD}
		j, src := MergeExtraction(in, Patch{City: "Ankara", EmploymentType: model.EmploymentInternship, DeadlineAt: "2027-01-01T00:00:00Z"})
		if j.City != "İzmir" || j.EmploymentType != model.EmploymentFullTime || j.DeadlineAt != "2026-12-01T00:00:00Z" {
			t.Errorf("job = %+v", j)
		}
		if src["city"] != SrcUser || src["employment_type"] != SrcJSONLD {
			t.Errorf("src = %v", src)
		}
	})
	t.Run("board value kept for fill-only fields, replaced for heuristic ones", func(t *testing.T) {
		in := base()
		in.Remote, in.City, in.EmploymentType = model.RemoteOnsite, "Ankara", model.EmploymentFullTime
		j, _ := MergeExtraction(in, Patch{Remote: model.RemoteHybrid, City: "Berlin", EmploymentType: model.EmploymentInternship})
		if j.Remote != model.RemoteOnsite || j.City != "Ankara" {
			t.Errorf("board data overwritten: %+v", j)
		}
		if j.EmploymentType != model.EmploymentInternship {
			t.Errorf("employment type is title-heuristic on the board side and may be replaced: %+v", j)
		}
	})
	t.Run("re-extraction refines its own earlier answer", func(t *testing.T) {
		in := base()
		in.City = "Ankara"
		in.FieldSrc = map[string]string{"city": SrcLLM}
		j, _ := MergeExtraction(in, Patch{City: "İstanbul"})
		if j.City != "İstanbul" {
			t.Errorf("city = %q", j.City)
		}
	})
	t.Run("lists and summary replaced wholesale, never nil", func(t *testing.T) {
		in := base()
		in.SkillsRequired = []string{"Old"}
		j, _ := MergeExtraction(in, Patch{Summary: "yeni"})
		if j.SkillsRequired == nil || len(j.SkillsRequired) != 0 || j.Summary != "yeni" || j.Requirements.Languages == nil {
			t.Errorf("job = %+v", j)
		}
	})
	t.Run("invalid role category ignored", func(t *testing.T) {
		j, _ := MergeExtraction(base(), Patch{RoleCategory: "wizard"})
		if j.RoleCategory != "other" {
			t.Errorf("role = %q", j.RoleCategory)
		}
	})
}

func TestRoleFilterAndBackfill(t *testing.T) {
	s := openTest(t)
	a := job("acme", "Backend Intern", "Ankara", model.EmploymentInternship, model.RemoteUnknown, "a")
	a.RoleCategory = "software"
	b := job("acme", "Marketing Intern", "Ankara", model.EmploymentInternship, model.RemoteUnknown, "b")
	b.RoleCategory = "business"
	c := job("acme", "Veri Analisti", "Ankara", model.EmploymentInternship, model.RemoteUnknown, "c") // no category yet
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b, c}); err != nil {
		t.Fatal(err)
	}
	// c (unclassified) and b (legacy "business") are re-guessed.
	n, err := s.BackfillRoleCategory(ctx)
	if err != nil || n != 2 {
		t.Fatalf("backfill = %d %v", n, err)
	}
	if j, _ := s.GetJob(ctx, 2); j.RoleCategory != "sales-marketing" {
		t.Errorf("legacy business job = %q", j.RoleCategory)
	}
	if n, _ := s.BackfillRoleCategory(ctx); n != 0 {
		t.Errorf("backfill is not idempotent: %d", n)
	}
	list, err := s.ListJobs(ctx, model.JobFilter{RoleCategories: []string{"software", "data"}}, model.Page{})
	if err != nil || list.Total != 2 {
		t.Fatalf("filtered = %d %v", list.Total, err)
	}
	all, _ := s.ListJobs(ctx, model.JobFilter{}, model.Page{})
	if all.Total != 3 || len(all.Facets.Roles) != 3 {
		t.Errorf("all=%d roles=%+v", all.Total, all.Facets.Roles)
	}
	// The role facet ignores its own constraint.
	if len(list.Facets.Roles) != 3 {
		t.Errorf("facet under role filter = %+v", list.Facets.Roles)
	}
}

func TestQueueEnqueueDedupAndRetry(t *testing.T) {
	s := openTest(t)
	ok, err := s.Enqueue(ctx, "extract", "k1", "{}", 0)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := s.Enqueue(ctx, "extract", "k1", "{}", 0); ok {
		t.Error("pending key must not be duplicated")
	}
	it, claimed, _ := s.ClaimNext(ctx, time.Now())
	if !claimed || it.Attempts != 1 {
		t.Fatalf("claim = %+v %v", it, claimed)
	}
	if ok, _ := s.Enqueue(ctx, "extract", "k1", "{}", 0); ok {
		t.Error("running key must not be duplicated")
	}
	final, err := s.FailItem(ctx, it, "boom", time.Now().Add(3600e9))
	if final || err != nil {
		t.Fatalf("first failure must schedule a retry: final=%v err=%v", final, err)
	}
	if _, claimed, _ := s.ClaimNext(ctx, time.Now()); claimed {
		t.Error("retry must wait until next_run_at")
	}
	it.Attempts = it.MaxAttempts
	if final, _ := s.FailItem(ctx, it, "boom", time.Now().Add(1)); !final {
		t.Error("exhausted attempts must fail for good")
	}
	// A failed key can be queued again.
	if ok, _ := s.Enqueue(ctx, "extract", "k1", "{}", 0); !ok {
		t.Error("failed key must be re-queueable")
	}
}

func TestUserPinnedRequirementsSurviveExtraction(t *testing.T) {
	s := openTest(t)
	ids, _, err := s.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{job("Acme", "Intern", "İstanbul", model.EmploymentInternship, model.RemoteOnsite, "1")})
	if err != nil {
		t.Fatal(err)
	}
	id := ids[0]
	for field, v := range map[string]string{"class_years": "2. sınıf", "gpa_min": "2,5", "graduation_window": ""} {
		if err := s.SetUserField(ctx, id, field, v); err != nil {
			t.Fatalf("%s: %v", field, err)
		}
	}
	if err := s.SetUserField(ctx, id, "gpa_min", "abc"); err == nil {
		t.Fatal("bad gpa must be rejected")
	}
	patch := Patch{Requirements: model.Requirements{ClassYears: "3-4. sınıf", GPAMin: 3.5, GraduationWindow: "2026 mezunu"}, Summary: "x"}
	if err := s.ApplyExtraction(ctx, id, patch, "2026-12-02T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	j, err := s.GetJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	r := j.Requirements
	if r.ClassYears != "2. sınıf" || r.GPAMin != 2.5 || r.GraduationWindow != "" {
		t.Fatalf("pinned requirements overwritten: %+v", r)
	}
	if j.FieldSrc["class_years"] != SrcUser {
		t.Fatalf("field_src = %v", j.FieldSrc)
	}
}
