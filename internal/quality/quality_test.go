package quality

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

var now = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func ts(d time.Duration) string { return model.FormatTime(now.Add(-d)) }

func codes(fs []Flag) string {
	var c []string
	for _, f := range fs {
		c = append(c, f.Code)
	}
	return strings.Join(c, ",")
}

func TestCleanJobHasNoFlags(t *testing.T) {
	j := Job{Title: "Software Intern", Company: "Acme", URL: "https://acme.example/jobs/1", PostedAt: ts(5 * 24 * time.Hour), Description: "Build things with Go and React."}
	if fs := Assess(j, now); len(fs) != 0 {
		t.Fatalf("unexpected flags: %+v", fs)
	}
}

func TestStale(t *testing.T) {
	old := Job{Company: "A", URL: "https://x.example", PostedAt: ts(61 * 24 * time.Hour)}
	if codes(Assess(old, now)) != CodeStale {
		t.Errorf("61 days old: %v", codes(Assess(old, now)))
	}
	edge := Job{Company: "A", URL: "https://x.example", PostedAt: ts(59 * 24 * time.Hour)}
	if len(Assess(edge, now)) != 0 {
		t.Error("59 days old must not be stale")
	}
	gone := Job{Company: "A", URL: "https://x.example", PostedAt: ts(2 * 24 * time.Hour), LastSeenAt: ts(3 * 24 * time.Hour), CompanyLastSuccess: ts(time.Hour)}
	if fs := Assess(gone, now); codes(fs) != CodeStale || !strings.Contains(fs[0].Detail, "taramasında görülmedi") {
		t.Errorf("not seen in last fetch: %+v", fs)
	}
	seen := gone
	seen.LastSeenAt = ts(time.Hour + time.Minute)
	if len(Assess(seen, now)) != 0 {
		t.Error("seen within the last fetch must not be stale")
	}
	noBoard := Job{Company: "A", URL: "https://x.example", LastSeenAt: ts(100 * 24 * time.Hour)}
	if len(Assess(noBoard, now)) != 0 {
		t.Error("jobs without a board have no not-seen rule")
	}
}

func TestSuspicious(t *testing.T) {
	cases := map[string]Job{
		"fee tr":          {Company: "X", URL: "https://a.example", Description: "Eğitim ücreti olarak 3000 TL yatırmanız gerekir. Kayıt ücreti iade edilmez."},
		"ucret karsiligi": {Company: "X", URL: "https://a.example", Description: "Ücret karşılığı eğitim sonrası işe alım garantisi."},
		"fee en":          {Company: "X", URL: "https://a.example", Description: "A small registration fee applies; you must pay for your training."},
		"no company":      {Company: "  ", URL: "https://a.example", Description: "Great role"},
		"personal mail":   {Company: "X", URL: "https://a.example/j", ApplyURL: "https://a.example/j", Description: "CV'nizi hr.ik1234@gmail.com adresine gönderin."},
		"get rich":        {Company: "X", URL: "https://a.example", Description: "Evden para kazan! Pasif gelir fırsatı."},
		"gift cards":      {Company: "X", URL: "https://a.example", Description: "You will be reimbursed after buying gift cards."},
	}
	for name, j := range cases {
		if c := codes(Assess(j, now)); !strings.Contains(c, CodeSuspicious) {
			t.Errorf("%s: not flagged (%q)", name, c)
		}
	}
	ok := map[string]Job{
		"legit":                     {Company: "X", URL: "https://a.example", Description: "Ücretsiz eğitim ve mentorluk sağlanır. Maaş ödenir. Ücretli staj."},
		"mail with real apply link": {Company: "X", URL: "https://a.example/j", ApplyURL: "https://ats.example/apply", Description: "Sorular için ik@gmail.com"},
		"company mail":              {Company: "X", URL: "https://a.example/j", Description: "Başvuru: ik@acme.com.tr"},
	}
	for name, j := range ok {
		if c := codes(Assess(j, now)); strings.Contains(c, CodeSuspicious) {
			t.Errorf("%s: wrongly flagged: %+v", name, Assess(j, now))
		}
	}
}

func TestMissingLink(t *testing.T) {
	if codes(Assess(Job{Company: "X"}, now)) != CodeNoLink {
		t.Error("no link not flagged")
	}
	if codes(Assess(Job{Company: "X", ApplyURL: "mailto:a@b.c", URL: "ftp://x"}, now)) != CodeNoLink {
		t.Error("non-http links must count as missing")
	}
	if len(Assess(Job{Company: "X", ApplyURL: "https://x.example"}, now)) != 0 {
		t.Error("apply URL alone is enough")
	}
}

const longDesc = "We are looking for a software engineering intern to join our platform team and work on backend services written in Go, with a focus on reliability, observability and clean APIs. You will pair with senior engineers, ship production code, write tests and take part in design reviews every week during the summer program."

func TestDuplicates(t *testing.T) {
	jobs := []Job{
		{ID: 5, Source: "greenhouse", CompanySlug: "acme", Company: "Acme Teknoloji A.Ş.", Title: "Software Engineer Intern", City: "istanbul", Description: longDesc},
		{ID: 9, Source: "email:linkedin", CompanySlug: "email-acme", Company: "Acme", Title: "Software Engineer Intern", City: "istanbul"},
		{ID: 12, Source: "email:indeed", CompanySlug: "email-acme", Company: "ACME Teknoloji", Title: "Software Engineer Intern (Backend)", City: "", Description: longDesc + " Apply today."},
		{ID: 20, Source: "email:linkedin", CompanySlug: "email-acme", Company: "Acme", Title: "Data Analyst Intern", City: "istanbul"},
		{ID: 21, Source: "lever", CompanySlug: "acme2", Company: "Acme", Title: "Software Engineer Intern", City: "ankara"},
		{ID: 30, Source: "greenhouse", CompanySlug: "globex", Company: "Globex", Title: "Software Engineer Intern", City: "istanbul"},
		{ID: 31, Source: "greenhouse", CompanySlug: "globex", Company: "Globex", Title: "Software Engineer Intern", City: "istanbul"},
	}
	g := FindDuplicates(jobs)
	for _, id := range []int64{5, 9, 12} {
		if g[id] != 5 {
			t.Errorf("job %d group = %d, want 5 (all groups: %v)", id, g[id], g)
		}
	}
	for _, id := range []int64{20, 21, 30, 31} {
		if _, ok := g[id]; ok {
			t.Errorf("job %d must not be in a duplicate group (%v)", id, g)
		}
	}
}

func TestSameCompany(t *testing.T) {
	if !sameCompany(companyTokens("Acme"), companyTokens("ACME Teknoloji A.Ş.")) {
		t.Error("prefix names should match")
	}
	if sameCompany(companyTokens("Acme"), companyTokens("Beta Acme")) {
		t.Error("different first word must not match")
	}
}
