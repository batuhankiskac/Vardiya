package collect

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

func TestR44JuniorBeforeManager(t *testing.T) {
	for _, title := range []string{"Junior Product Manager", "Jr. Account Manager", "Junior Project Manager", "Associate Product Manager"} {
		if got := ClassifySeniority(title, model.EmploymentFullTime); got != "junior" {
			t.Errorf("%q is %q, want junior", title, got)
		}
	}
	for title, want := range map[string]string{"Product Manager": "manager", "Manager, Junior Programs": "manager", "Senior Manager": "manager", "Associate Director": "director"} {
		if got := ClassifySeniority(title, model.EmploymentFullTime); got != want {
			t.Errorf("%q is %q, want %s", title, got, want)
		}
	}
}

func TestR44DepartmentIsNoLevel(t *testing.T) {
	for _, title := range []string{"Genel Müdürlük Güvenlik Görevlisi", "Temizlik Personeli (Genel Müdürlük)", "Bölge Müdürlüğü Satış Temsilcisi",
		"İnsan Kaynakları Müdürlüğü Memuru", "Genel Müdür Şoförü", "Direktör Asistanı", "Müdür Asistanı", "Yönetici Sekreteri", "Assistant to the Managing Director"} {
		if got := ClassifySeniority(title, model.EmploymentFullTime); got != "" {
			t.Errorf("%q is %q, want no level", title, got)
		}
	}
	for title, want := range map[string]string{"Genel Müdür": "director", "Genel Müdür Yardımcısı": "director", "Mağaza Müdürü": "manager", "Bölge Müdürü": "manager"} {
		if got := ClassifySeniority(title, model.EmploymentFullTime); got != want {
			t.Errorf("%q is %q, want %s", title, got, want)
		}
	}
}

func TestR44FeedWithoutEmployer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<rss><channel>
<item><title>Garson</title><link>https://ilan.example/ilan/101</link><description>Kadıköy, balık restoranı, akşam vardiyası</description></item>
<item><title>Garson</title><link>https://ilan.example/ilan/202</link><description>Beşiktaş, otel, sabah vardiyası</description></item>
</channel></rss>`))
	}))
	defer srv.Close()
	d, err := sources.ParseDef([]byte("id: ilan\nname: İlan Panosu\nkind: rss\nrequest:\n  url: " + srv.URL + "/feed\nfields:\n  title: title\n  url: link\n  description: description\n"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&sources.Declarative{Def: d}).Fetch(context.Background(), srv.Client(), sources.Request{Company: d.Company()})
	if err != nil || len(res.Jobs) != 2 {
		t.Fatal(err, len(res.Jobs))
	}
	var jobs []model.Job
	for _, r := range res.Jobs {
		jobs = append(jobs, Normalize(d.Company(), r))
	}
	if out := Dedup(jobs); len(out) != 2 {
		t.Errorf("two postings with their own pages became %d job", len(out))
	}
	co := model.Company{Slug: "secretcv", Name: "SecretCV", ATS: model.ATSSecretCV}
	a := Normalize(co, sources.RawJob{SourceID: "1", URL: "https://x/a-1", Title: "Satış Danışmanı", LocationText: "İstanbul"})
	b := Normalize(co, sources.RawJob{SourceID: "2", URL: "https://x/b-2", Title: "Satış Danışmanı", LocationText: "İstanbul"})
	if out := Dedup([]model.Job{a, b}); len(out) != 2 {
		t.Errorf("two postings of unnamed employers became %d job", len(out))
	}
}

func TestR44NotAnInternship(t *testing.T) {
	for _, title := range []string{"Avukat (Stajını Tamamlamış)", "Stajını Bitirmiş Avukat", "Staj Koordinatörü", "Internship Program Coordinator", "Customer Team Member, Co-op"} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != model.EmploymentFullTime {
			t.Errorf("%q (board: full time) is %q", title, got)
		}
	}
	for _, title := range []string{"Stajyer Avukat", "Yaz Stajı", "Software Engineering Internship", "Engineering Co-op"} { // pass today
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != model.EmploymentInternship {
			t.Errorf("%q is %q, want internship", title, got)
		}
	}
}

func TestR44FullOrPartTime(t *testing.T) {
	for _, title := range []string{"Barista (Full Time / Part Time)", "Tam/Yarı Zamanlı Kasiyer", "Full-time or part-time Nurse"} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got == model.EmploymentPartTime {
			t.Errorf("%q (board: full time) is %q: hidden from who wants full time", title, got)
		}
	}
}

func TestR44CountryFilterPlacesInWords(t *testing.T) {
	for loc, want := range map[string]bool{"London or Istanbul": true, "London, Istanbul": true, "Berlin, Istanbul, Remote": true,
		"London, Paris": false, "Dublin, OH, USA": false} {
		co := model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "b", Countries: []string{"TR"}}
		c, st := setup(t, &fakeSource{boards: map[string][]sources.RawJob{"b": {raw("1", "Accountant", loc)}}}, []model.Company{co}, nil)
		if _, err := c.FetchCompanies(context.Background(), "acme"); err != nil {
			t.Fatal(err)
		}
		if s, err := st.Stats(context.Background()); err != nil || (s.Open == 1) != want {
			t.Errorf("%q: open jobs = %d, kept should be %v (%v)", loc, s.Open, want, err)
		}
	}
}

func TestR44LevelsInRanges(t *testing.T) {
	for title, want := range map[string]string{"Junior / Senior Developer": "", "Müdür Yardımcısı": "manager", "Senior Assistant Manager": "manager", "Satış Müdürlüğü": "", "Secretary General": ""} {
		if got := ClassifySeniority(title, model.EmploymentFullTime); got != want {
			t.Errorf("%q is %q, want %q", title, got, want)
		}
	}
	for _, title := range []string{"Software Engineer, Co-op", "Finance Co-op", "Marketing Intern (Full Time / Part Time)", "Graduate Program"} {
		if got := ClassifyEmployment(title, model.EmploymentFullTime); got != model.EmploymentInternship && got != model.EmploymentNewGrad {
			t.Errorf("%q is %q", title, got)
		}
	}
	if got := ClassifyEmployment("Kasiyer (Tam/Yarı Zamanlı)", model.EmploymentPartTime); got != model.EmploymentUnknown {
		t.Errorf("either is %q", got)
	}
}
