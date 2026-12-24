package apply

import (
	"context"
	"errors"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type r26Fail struct {
	*fakeRunner
	fail map[string]bool
}

func (r *r26Fail) Run(c context.Context, t llm.Task, q llm.Request) (llm.Response, error) {
	if r.fail[t.Name] {
		return llm.Response{}, errors.New("HTTP 503")
	}
	return r.fakeRunner.Run(c, t, q)
}
func TestBughuntR26GenerateWipesLetter(t *testing.T) {
	ctx := context.Background()
	r := &r26Fail{okRunner(), map[string]bool{}}
	e, id := newEngine(t, r)
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	_, _ = e.SaveLetter(ctx, id, "My own letter.")
	_, _ = e.SaveAnswers(ctx, id, []AnswerEdit{{QWhyCompany, "My own reason."}})
	r.fail["apply_letter"], r.fail["apply_answers"] = true, true
	v, err := e.Generate(ctx, id, "en", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v.Letter.Text != "My own letter." {
		t.Errorf("letter lost: %q", v.Letter.Text)
	}
	for _, a := range v.Answers {
		if a.Key == QWhyCompany && a.Text != "My own reason." {
			t.Errorf("answer lost: %+v", a)
		}
	}
}
func TestBughuntR26International(t *testing.T) {
	p, _ := fixtureProfile(t)
	p.Preferences.EarliestStart = "2026-06"
	p.Preferences.InternshipMonthsMin, p.Preferences.InternshipMonthsMax = 3, 6
	p.Preferences.CareerStage = "new_grad"
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	for _, title := range []string{"International Sales Specialist", "Internal Auditor"} {
		j := model.Job{Title: title, EmploymentType: model.EmploymentFullTime}
		if s := availabilityAnswer(p, j, "en", now); strings.Contains(s, "internship") {
			t.Errorf("%s: %s", title, s)
		}
		if s := stageLine(p, j, now); strings.Contains(s, "internship") {
			t.Errorf("%s: %s", title, s)
		}
	}
}
func TestBughuntR26Months(t *testing.T) {
	p, _ := fixtureProfile(t)
	p.Preferences.CareerStage = "student"
	p.Preferences.InternshipMonthsMin = 3
	if s := availabilityLine(p, model.Job{Title: "Intern"}, time.Now()); strings.Contains(s, "3-0") {
		t.Error(s)
	}
}
func r26Typst(t *testing.T, e *Engine) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake program is a shell script")
	}
	bin := filepath.Join(t.TempDir(), "typst")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'typst 0.14.0'; exit 0; fi\nfor a; do last=$a; done\necho x > \"$last\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.Store.SetSetting(context.Background(), model.SettingTypstPath, bin); err != nil {
		t.Fatal(err)
	}
}
func TestBughuntR26LangVariantEdits(t *testing.T) {
	ctx := context.Background()
	r := okRunner()
	e, id := newEngine(t, r)
	r26Typst(t, e)
	if _, err := e.Generate(ctx, id, "en", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SaveCV(ctx, id, []BulletEdit{{"exp.atolye.b1", "Added paging for the billing team."}, {"proj.webserv.b1", "Wrote an HTTP/1.1 server in C++98."}}); err != nil {
		t.Fatal(err)
	}
	var sent string
	e.LLM = r26Spy{r, &sent}
	if _, err := e.LangVariant(ctx, id, "tr", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent, "Added paging for the billing team") {
		t.Errorf("the edited bullet was not used for the other language")
	}
}

type r26Spy struct {
	r    *fakeRunner
	sent *string
}

func (s r26Spy) Run(c context.Context, t llm.Task, q llm.Request) (llm.Response, error) {
	if t.Name == "apply_rephrase" {
		*s.sent = q.User
	}
	return s.r.Run(c, t, q)
}
