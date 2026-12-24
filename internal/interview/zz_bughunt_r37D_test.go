package interview

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// The interview prompt lost the company website once the user switched the
// source off.
func TestBughuntR37DWebsiteOfDisabledSource(t *testing.T) {
	ctx := context.Background()
	e, _, _ := newEngine(t, &fakeRunner{})
	if err := e.Store.AddUserCompany(ctx, model.Company{Slug: "beta-clinic", Name: "Beta Clinic", ATS: model.ATSLever, Board: "beta", Website: "https://beta.example"}); err != nil {
		t.Fatal(err)
	}
	job := model.Job{Company: "Beta Clinic", CompanySlug: "beta-clinic", EmployerSlug: "betaclinic"}
	for _, off := range []bool{false, true} {
		if err := e.Store.SetCompanyDisabled(ctx, "beta-clinic", off); err != nil {
			t.Fatal(err)
		}
		got, err := e.companyContext(ctx, job)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, "Website: https://beta.example") {
			t.Errorf("disabled=%v: no website in %q", off, got)
		}
	}
}
