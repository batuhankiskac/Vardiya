package sources_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// An İŞKUR posting for the whole country got the words of the form as its city.
func TestBughuntISKURWholeCountryHasNoCity(t *testing.T) {
	page, err := os.ReadFile("testdata/iskur_search.html")
	if err != nil {
		t.Fatal(err)
	}
	form, _ := os.ReadFile("testdata/iskur_form.html")
	const recorded = "İl Geneli Başvuru  (TRABZON / ORTAHİSAR) "
	if !strings.Contains(string(page), recorded) {
		t.Fatal("fixture changed")
	}
	for il, want := range map[string]string{
		recorded:                           "TRABZON",
		"Türkiye Geneli Başvuru (TÜRKİYE)": "",
		"Türkiye Geneli Başvuru":           "",
	} {
		srv := r6bServer(t, func(p, q, body string) (int, string) {
			if strings.Contains(p, "Detay") {
				return 404, ""
			}
			if body == "" {
				return 200, string(form)
			}
			return 200, strings.ReplaceAll(string(page), recorded, il)
		})
		s := &sources.ISKUR{BaseURL: srv.URL}
		res, err := s.Fetch(context.Background(), srv.Client(), sources.Request{Company: model.Company{Slug: "iskur", Name: "İŞKUR", ATS: model.ATSISKUR}})
		if err != nil || len(res.Jobs) == 0 {
			t.Fatal(err, len(res.Jobs))
		}
		if got := res.Jobs[0].CityHint; got != want {
			t.Errorf("%q: city %q, want %q", il, got, want)
		}
	}
}

// A call whose deadline was extended kept the old "Son başvuru" in its text.
func TestBughuntKKExtendedDeadlineInText(t *testing.T) {
	for name, days := range map[string][2]string{"same day (control)": {"01", "01"}, "extended": {"01", "15"}} {
		ctx := context.Background()
		day := days[0]
		srv := r6bServer(t, func(p, _, _ string) (int, string) {
			if strings.HasSuffix(p, "GetIseAlimPage") {
				return 200, `{"searchIlan":[{"guid":"g1","kurumAdi":"Ankara Üniversitesi","ilanBaslik":"Personel Alımı","ilanTipi":1,"bitTarih":"2027-02-` + day + `T23:59:00"}]}`
			}
			return 200, `{"ilanMetni":"` + strings.Repeat("KPSS P3 en az 70 puan. ", 40) + `"}`
		})
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		co := model.Company{Slug: "kariyerkapisi", Name: "Kariyer Kapısı", ATS: model.ATSKariyerKapisi}
		if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
			t.Fatal(err)
		}
		col := collect.New(st, sources.Registry{model.ATSKariyerKapisi: &sources.KariyerKapisi{APIURL: srv.URL, SiteURL: srv.URL}}, collect.Options{Client: srv.Client()})
		for _, day = range days {
			if p, err := col.FetchCompanies(ctx, co.Slug); err != nil || p.Failed != 0 {
				t.Fatal(err, p.LastError)
			}
		}
		j, err := st.GetJob(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(j.DeadlineAt, "2027-02-"+days[1]) || !strings.Contains(j.DescriptionText, "KPSS") {
			t.Errorf("%s: deadline %s, text %q", name, j.DeadlineAt, j.DescriptionText)
		}
		if days[1] != days[0] && strings.Contains(j.DescriptionText, "Son başvuru: "+days[0]) {
			t.Errorf("%s: deadline %s, but the text says %q", name, j.DeadlineAt, j.DescriptionText)
		}
	}
}
