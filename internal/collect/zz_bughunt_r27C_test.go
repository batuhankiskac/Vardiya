package collect

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// A public body publishes several calls with the same general title, at once
// or some months apart. Each has its own positions and deadline.
func TestBughuntR27CPublicCallsAreNotOneJob(t *testing.T) {
	ctx := t.Context()
	call := func(id, text, deadline string) sources.RawJob {
		return sources.RawJob{SourceID: id, Title: "SÖZLEŞMELİ PERSONEL ALIM İLANI", Company: "ÖRNEK ÜNİVERSİTESİ REKTÖRLÜĞÜ", CountryHint: "TR",
			URL: "https://example.com/" + id, DescriptionHTML: text, DeadlineAt: deadline}
	}
	co := model.Company{Slug: "kariyerkapisi", Name: "Kariyer Kapısı", ATS: model.ATSKariyerKapisi, Board: "feed"}
	src := &bhSource{ats: model.ATSKariyerKapisi, jobs: []sources.RawJob{call("a", "12 hemşire", "2026-12-24T20:59:59Z")}}
	st, c := bhSetup(t, co, src)
	bhFetch(t, c, "kariyerkapisi")
	if err := st.SetUserState(ctx, 1, model.StateHidden); err != nil {
		t.Fatal(err)
	}
	src.jobs = []sources.RawJob{call("b", "4 avukat", "2027-01-10T20:59:59Z"), call("c", "7 teknisyen, 3 tekniker", "2027-02-10T20:59:59Z")}
	bhFetch(t, c, "kariyerkapisi")
	l, err := st.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	fresh := map[string]string{}
	for _, j := range l.Items {
		if j.UserState == model.StateNew {
			full, err := st.GetJob(ctx, j.ID)
			if err != nil {
				t.Fatal(err)
			}
			fresh[full.SourceID] = j.DeadlineAt
		}
	}
	if len(fresh) != 2 || fresh["b"] != "2027-01-10T20:59:59Z" || fresh["c"] != "2027-02-10T20:59:59Z" {
		t.Errorf("new calls = %v, want b and c with their own deadlines", fresh)
	}
}

func TestBughuntR27CPartTimeTitle(t *testing.T) {
	for title, want := range map[string]model.EmploymentType{
		"Kısmi Zamanlı Öğretmen": model.EmploymentPartTime, "Kasiyer (Kısmi Süreli)": model.EmploymentPartTime,
		"Kısmi Kabul Sorumlusu": model.EmploymentFullTime,
	} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != want {
			t.Errorf("%s = %q, want %q", title, got, want)
		}
	}
}
