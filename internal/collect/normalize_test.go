package collect

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

func TestClassifyEmployment(t *testing.T) {
	cases := []struct {
		title string
		hint  model.EmploymentType
		want  model.EmploymentType
	}{
		{"Software Engineering Intern", model.EmploymentFullTime, model.EmploymentInternship},
		{"Summer Internship 2027 (Helsinki)", "", model.EmploymentInternship},
		{"Yazılım Stajyeri", "", model.EmploymentInternship},
		{"YAZILIM STAJYERİ", "", model.EmploymentInternship},
		{"Uzun Dönem Staj Programı", "", model.EmploymentInternship},
		{"Future Commencer Summer Internship Program / Design", "", model.EmploymentInternship},
		{"Internal Tools Engineer", model.EmploymentFullTime, model.EmploymentFullTime},
		{"International Sales Manager", "", model.EmploymentUnknown},
		{"Software Engineer (New Grad)", model.EmploymentFullTime, model.EmploymentNewGrad},
		{"Junior Backend Developer", "", model.EmploymentUnknown},
		{"Junior Accountant", model.EmploymentFullTime, model.EmploymentFullTime},
		{"Entry Level Sales Associate", "", model.EmploymentUnknown},
		{"Management Trainee Programı", "", model.EmploymentNewGrad},
		{"Yeni Mezun Yazılım Mühendisi", "", model.EmploymentNewGrad},
		{"Graduate Program - Data", "", model.EmploymentNewGrad},
		{"Senior Backend Engineer", model.EmploymentFullTime, model.EmploymentFullTime},
		{"Customer Support (Part-time)", "", model.EmploymentPartTime},
		{"Financial Reporting Executive (Fixed-term)", model.EmploymentFullTime, model.EmploymentContract},
		{"Data Analyst", model.EmploymentInternship, model.EmploymentInternship},
	}
	for _, c := range cases {
		if got := ClassifyEmployment(c.title, c.hint); got != c.want {
			t.Errorf("%q (hint %q) = %q, want %q", c.title, c.hint, got, c.want)
		}
	}
}

func TestClassifySeniority(t *testing.T) {
	cases := []struct {
		title string
		et    model.EmploymentType
		want  string
	}{
		{"Junior Backend Developer", model.EmploymentUnknown, "junior"},
		{"Muhasebe Uzman Yardımcısı", model.EmploymentFullTime, "junior"},
		{"Satış Müdürü", model.EmploymentFullTime, "manager"},
		{"Üretim Şefi", model.EmploymentFullTime, "manager"},
		{"Yönetici Asistanı", model.EmploymentFullTime, ""},
		{"Executive Assistant", model.EmploymentFullTime, ""},
		{"Head of Finance", model.EmploymentFullTime, "director"},
		{"Staff Engineer", model.EmploymentFullTime, "senior"},
		{"Principal Engineer", model.EmploymentFullTime, "senior"},
		{"Takım Lideri", model.EmploymentFullTime, "lead"},
		{"Kıdemli Hemşire", model.EmploymentFullTime, "senior"},
		{"Hemşire", model.EmploymentFullTime, ""},
		{"Pazarlama Stajyeri", model.EmploymentInternship, "intern"},
		{"Yeni Mezun Satış Temsilcisi", model.EmploymentNewGrad, "junior"},
	}
	for _, c := range cases {
		if got := ClassifySeniority(c.title, c.et); got != c.want {
			t.Errorf("ClassifySeniority(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

func TestClassifyRemote(t *testing.T) {
	cases := []struct {
		title, loc string
		hint       model.Remote
		want       model.Remote
	}{
		{"Engineer", "Remote, EMEA", "", model.RemoteRemote},
		{"Engineer", "İstanbul (Hibrit)", "", model.RemoteHybrid},
		{"Engineer", "Uzaktan", "", model.RemoteRemote},
		{"Engineer", "Istanbul", "", model.RemoteUnknown},
		{"Engineer", "Istanbul", model.RemoteOnsite, model.RemoteOnsite},
		{"Engineer", "Remote - Turkey", model.RemoteOnsite, model.RemoteRemote},
		{"Engineer (Remote)", "Berlin", "", model.RemoteRemote},
	}
	for _, c := range cases {
		if got := contract.ClassifyRemote(c.title, c.loc, c.hint); got != c.want {
			t.Errorf("%q/%q hint %q = %q, want %q", c.title, c.loc, c.hint, got, c.want)
		}
	}
}

func TestResolvePlace(t *testing.T) {
	cases := []struct {
		loc, cityHint, countryHint string
		city, country              string
	}{
		{"Istanbul, Turkey", "", "", "İstanbul", "TR"},
		{"İSTANBUL", "", "", "İstanbul", "TR"},
		{"Izmir, Turkey", "", "", "İzmir", "TR"},
		{"Remote job", "Istanbul", "TR", "İstanbul", "TR"},
		{"İstanbul, Türkiye", "İstanbul", "tr", "İstanbul", "TR"},
		{"Remote, EMEA", "", "", "", ""},
		{"Remote - Turkey", "", "", "", "TR"},
		{"London / Berlin", "", "", "London", "GB"},
		{"Muğla", "Muğla", "tr", "Muğla", "TR"},
		{"New York, NY", "", "United States", "New York", "US"},
	}
	for _, c := range cases {
		city, country := contract.ResolvePlace(c.loc, c.cityHint, c.countryHint)
		if city != c.city || country != c.country {
			t.Errorf("%q (%q,%q) = (%q,%q), want (%q,%q)", c.loc, c.cityHint, c.countryHint, city, country, c.city, c.country)
		}
	}
}

func TestSanitizeHTML(t *testing.T) {
	in := `<p onclick="x()">Hi <b>there</b><script>alert(1)</script><img src="http://t/x.png"><iframe src="http://e"></iframe>
		<a href="javascript:alert(1)">bad</a> <a href="https://example.com/a">ok</a><style>p{}</style></p>`
	out := SanitizeHTML(in)
	for _, bad := range []string{"script", "onclick", "<img", "iframe", "javascript:", "<style"} {
		if strings.Contains(out, bad) {
			t.Errorf("sanitized output still contains %q: %s", bad, out)
		}
	}
	if !strings.Contains(out, `href="https://example.com/a"`) || !strings.Contains(out, "<b>there</b>") {
		t.Errorf("safe markup lost: %s", out)
	}
	if txt := htmlToText("<p>One&amp;Two</p><ul><li>a</li><li>b</li></ul>"); txt != "One&Two\na\nb" {
		t.Errorf("htmlToText = %q", txt)
	}
}

func TestDetectLanguage(t *testing.T) {
	if got := contract.DetectLanguage("Yazılım geliştirme ekibimiz için deneyimli ve takım çalışmasına yatkın bir mühendis arıyoruz"); got != "tr" {
		t.Errorf("tr text = %q", got)
	}
	if got := contract.DetectLanguage("We are looking for an engineer with experience in Go and the cloud"); got != "en" {
		t.Errorf("en text = %q", got)
	}
}

func TestNormalizeAndCanonicalKey(t *testing.T) {
	co := model.Company{Slug: "dreamgames", Name: "Dream Games", ATS: model.ATSLever}
	j := Normalize(co, sources.RawJob{
		SourceID: "x1", URL: "https://jobs.lever.co/dreamgames/x1", Title: "  Software   Engineer (New Grad) ",
		LocationText: "Istanbul", CountryHint: "TR", RemoteHint: model.RemoteOnsite, EmploymentHint: model.EmploymentFullTime,
		DescriptionHTML: "<p>We build games with the team and you</p>",
	})
	if j.Title != "Software Engineer (New Grad)" || j.EmploymentType != model.EmploymentNewGrad || j.Seniority != "junior" {
		t.Errorf("job: %+v", j)
	}
	if j.City != "İstanbul" || j.Country != "TR" || j.Remote != model.RemoteOnsite || j.Language != "en" {
		t.Errorf("place/lang: %q %q %q %q", j.City, j.Country, j.Remote, j.Language)
	}
	if j.CanonicalKey != "dreamgames|software engineer new grad|istanbul" {
		t.Errorf("key = %q", j.CanonicalKey)
	}
	if len(j.Postings) != 1 || j.Postings[0].SourceID != "x1" {
		t.Errorf("postings: %+v", j.Postings)
	}
	// Folding makes differently cased / Turkish-lettered titles collide.
	if CanonicalKey("x", "YAZILIM MÜHENDİSİ", "İstanbul") != CanonicalKey("x", "Yazılım Mühendisi", "istanbul") {
		t.Error("canonical keys should fold case and Turkish letters")
	}
}

func TestNormalizeJSONLDProvenance(t *testing.T) {
	co := model.Company{Slug: "secretcv", Name: "SecretCV", ATS: model.ATSSecretCV}
	raw := sources.RawJob{
		SourceID: "1", URL: "https://www.secretcv.com/x", Title: "Yazılım Mühendisi",
		PostedAt: "2026-12-01T00:00:00Z", DeadlineAt: "2026-12-31T20:59:59Z",
		EmploymentHint: model.EmploymentFullTime, CityHint: "İstanbul", CountryHint: "TR",
		Structured: []string{"posted_at", "deadline", "employment_type", "city", "country"},
	}
	j := Normalize(co, raw)
	for _, field := range []string{"posted_at", "deadline", "employment_type", "city", "country"} {
		if j.FieldSrc[field] != "jsonld" {
			t.Errorf("field_src[%s] = %q, want jsonld (all: %v)", field, j.FieldSrc[field], j.FieldSrc)
		}
	}
}

func TestDedup(t *testing.T) {
	co := model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse}
	a := Normalize(co, sources.RawJob{SourceID: "1", URL: "https://a/1", Title: "Backend Engineer", LocationText: "Istanbul", PostedAt: "2026-12-10T00:00:00Z", DescriptionHTML: "<p>short</p>"})
	b := Normalize(co, sources.RawJob{SourceID: "2", URL: "https://a/2", ApplyURL: "https://a/2/apply", Title: "Backend  engineer", LocationText: "İstanbul, Turkey", PostedAt: "2026-12-01T00:00:00Z", DescriptionHTML: "<p>a much longer description</p>"})
	c := Normalize(co, sources.RawJob{SourceID: "3", URL: "https://a/3", Title: "Backend Engineer", LocationText: "Ankara"})
	again := a // exact repeat of a posting must not duplicate the posting list
	out := Dedup([]model.Job{a, b, c, again})
	if len(out) != 2 {
		t.Fatalf("dedup = %d jobs, want 2", len(out))
	}
	m := out[0]
	if len(m.Postings) != 2 || m.Postings[0].SourceID != "1" || m.Postings[1].SourceID != "2" {
		t.Errorf("merged postings: %+v", m.Postings)
	}
	if m.PostedAt != "2026-12-01T00:00:00Z" || m.ApplyURL != "https://a/2/apply" || !strings.Contains(m.DescriptionText, "longer") {
		t.Errorf("merge fields: posted=%q apply=%q desc=%q", m.PostedAt, m.ApplyURL, m.DescriptionText)
	}
	if out[1].City != "Ankara" {
		t.Errorf("different city must stay separate: %+v", out[1])
	}
}

// FAZ 6C: the structured salary is parsed at ingestion (salary.ApplyToJob
// inside Normalize), so the store only writes columns. This covers the
// end-to-end "pay text becomes structured columns" behaviour that the store
// used to do itself.
func TestNormalizeParsesSalary(t *testing.T) {
	co := model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever}
	j := Normalize(co, sources.RawJob{SourceID: "s1", Title: "Muhasebe Uzmanı", SalaryText: "35.000 - 45.000 TL net"})
	if j.SalaryMin == nil || *j.SalaryMin != 35000 || *j.SalaryMax != 45000 ||
		j.SalaryCurrency != "TRY" || j.SalaryPeriod != "month" || j.SalaryNet == nil || !*j.SalaryNet {
		t.Errorf("parsed salary: %+v", j)
	}
	// An unreadable text stays text only: the structured fields are cleared.
	j = Normalize(co, sources.RawJob{SourceID: "s2", Title: "Kasiyer", SalaryText: "Maaş + prim"})
	if j.SalaryMin != nil || j.SalaryMax != nil || j.SalaryCurrency != "" || j.SalaryPeriod != "" || j.SalaryNet != nil {
		t.Errorf("unreadable text must leave no structured salary: %+v", j)
	}
	if j.SalaryText != "Maaş + prim" {
		t.Errorf("text kept: %q", j.SalaryText)
	}
}
