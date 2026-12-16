package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func firstJob(t *testing.T, w *world) int64 {
	t.Helper()
	ids := seedJobs(t, w.st, 1, goDesc)
	return ids[0]
}

// A bullet strengthened by the user replaces its old version everywhere, even
// when the model still names the old ID.
func TestSupersededBulletNeverReachesThePackage(t *testing.T) {
	w := newWorld(t)
	jobID := firstJob(t, w)
	e := &w.profile.Experience[0]
	e.Bullets = append(e.Bullets, profile.Bullet{Text: "Go REST servisine sayfalama ekleyerek yanıt süresini kısalttı.", Supersedes: "exp.atolye.b1"})
	profile.Normalize(w.profile)
	bl := w.profile.Experience[0].Bullets
	newID := bl[len(bl)-1].ID
	w.prov.set("cv_selection", func(int, llm.Request) (string, error) {
		return `{"fact_ids":["exp.atolye.b1","` + newID + `","proj.webserv.b1"],"skills":["skill.go"],"rationale_tr":"x"}`, nil
	})
	w.prov.set("cv_bullets", func(_ int, r llm.Request) (string, error) {
		if strings.Contains(r.User, "[exp.atolye.b1]") {
			t.Error("the superseded bullet was offered to the rephrase step")
		}
		return `{"bullets":[{"fact_id":"` + newID + `","text":"Added pagination to a Go REST service."},{"fact_id":"proj.webserv.b1","text":"Wrote an HTTP/1.1 server in C++98."}]}`, nil
	})
	v, err := w.apply.Generate(ctx, jobID, "en", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if newID == "" {
		t.Fatal("test setup: replacement bullet has no id")
	}
	for _, b := range v.BulletViews {
		if b.FactID == "exp.atolye.b1" {
			t.Errorf("superseded bullet in the package: %+v", b)
		}
	}
	if len(v.BulletViews) != 2 {
		t.Errorf("bullets: %+v", v.BulletViews)
	}
}

// The full path through Typst: PDF is written next to the letter, the ATS
// re-read finds the name and headings, and the folder is part of a backup.
func TestRenderPDFAndATSCheck(t *testing.T) {
	if testing.Short() {
		t.Skip("renders a PDF")
	}
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst binary not installed")
	}
	w := newWorld(t)
	jobID := firstJob(t, w)
	if _, err := w.apply.Generate(ctx, jobID, "tr", "", nil); err != nil {
		t.Fatal(err)
	}
	folder, pdf, err := w.apply.WriteFiles(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(pdf)
	if err != nil || !strings.HasPrefix(string(b), "%PDF") {
		t.Fatalf("pdf: %v", err)
	}
	if _, err := os.Stat(filepath.Join(folder, "on-yazi.txt")); err != nil {
		t.Error(err)
	}
	rep, err := w.apply.CheckATS(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Pages != 1 {
		t.Errorf("CV pages = %d", rep.Pages)
	}
	for _, c := range rep.Checks {
		t.Logf("%s ok=%v", c.Name, c.OK)
	}
	if !rep.OK {
		t.Errorf("ATS check failed: %+v", rep.Checks)
	}
	if j, _ := w.st.GetJob(ctx, jobID); j.Title == "" || j.UserState != model.StatePreparing {
		t.Errorf("job: %+v", j.UserState)
	}
}

// Marking the package "applied" again (or editing its status) after the job has
// moved on in the tracker must not drag the job back to "applied".
func TestPackageStatusDoesNotRegressTrackerState(t *testing.T) {
	w := newWorld(t)
	jobID := firstJob(t, w)
	if _, err := w.apply.Generate(ctx, jobID, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply.SetStatus(ctx, jobID, "applied"); err != nil {
		t.Fatal(err)
	}
	if err := w.st.SetUserState(ctx, jobID, model.StateInterview); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply.SetStatus(ctx, jobID, "applied"); err != nil {
		t.Fatal(err)
	}
	if j, _ := w.st.GetJob(ctx, jobID); j.UserState != model.StateInterview {
		t.Errorf("job regressed to %s", j.UserState)
	}
	// Undoing "applied" on a job that is already in an interview keeps the interview too.
	if _, err := w.apply.SetStatus(ctx, jobID, "ready"); err != nil {
		t.Fatal(err)
	}
	if j, _ := w.st.GetJob(ctx, jobID); j.UserState != model.StateInterview {
		t.Errorf("job regressed to %s", j.UserState)
	}
}
