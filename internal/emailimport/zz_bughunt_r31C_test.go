package emailimport

import "testing"

const (
	r31cLI  = "https://www.linkedin.com/comm/jobs/view/4012345678/?trackingId=x"
	r31cLI2 = "https://www.linkedin.com/comm/jobs/view/4012345679/?trackingId=y"
	r31cIN  = "https://tr.indeed.com/rc/clk/dl?jk=1a2b3c4d5e6f7a8b&from=ja"
	r31cGD  = "https://www.glassdoor.com/partner/jobListing.htm?pos=101&jobListingId=1009876543"
)

func TestBughuntR31CAlertFields(t *testing.T) {
	nurse, head := [3]string{"Nurse", "Acme Hospital", "Istanbul, Turkey"}, [3]string{"Head Nurse", "Beta Clinic", "Ankara"}
	for name, c := range map[string]struct {
		body string
		want [][3]string
	}{
		"note under the place": {"Your job alert for nurse in Istanbul\n2 new jobs match your preferences.\n\nNurse\nAcme Hospital\nIstanbul, Turkey\nThis company is actively hiring\nView job: " + r31cLI +
			"\n\n--------------\n\nHead Nurse\nBeta Clinic\nAnkara\nApply with resume & profile\nView job: " + r31cLI2 + "\n", [][3]string{nurse, head}},
		"no blank line above":  {"Jobs for you:\nNurse\nAcme Hospital\nIstanbul, Turkey\nView job: " + r31cLI, [][3]string{nurse}},
		"long text above":      {"Hello,\nthis week we found\nmany openings\nfor you and\nyour friends.\nNurse\nAcme Hospital\nIstanbul, Turkey\nView job: " + r31cLI, [][3]string{nurse}},
		"quoted forward":       {"> Nurse\n> Acme Hospital\n> Istanbul, Turkey\n> View job: " + r31cLI + "\n>\n> Head Nurse\n> Beta Clinic\n> Ankara\n> View job: " + r31cLI2, [][3]string{nurse, head}},
		"Outlook as text":      {"[Acme logo]<" + r31cLI + ">\n\nNurse<" + r31cLI + ">\nAcme Hospital · Istanbul, Turkey\n\nHead Nurse<" + r31cLI2 + ">\nBeta Clinic · Ankara\n", [][3]string{nurse, head}},
		"Outlook, link below":  {"Nurse\nAcme Hospital\nIstanbul, Turkey\nTo the job<" + r31cLI + ">\n", [][3]string{nurse}},
		"separator in a span":  {`<a href="` + r31cIN + `">Nurse</a><br><span>Acme Hospital</span><span> - </span><span>Istanbul, Turkey</span>`, [][3]string{nurse}},
		"rating after company": {`<a href="` + r31cIN + `">Nurse</a><table><tr><td>Acme Hospital</td><td>3,7</td></tr><tr><td>Istanbul, Turkey</td></tr></table>`, [][3]string{nurse}},
		"note after both":      {`<a href="` + r31cLI + `">Nurse</a><p>Acme Hospital · Istanbul, Turkey</p><p>This company is actively hiring</p>`, [][3]string{nurse}},
		"pay after both":       {`<a href="` + r31cIN + `">Nurse</a><p>Acme Hospital - Istanbul, Turkey</p><p>35.000 TL - 45.000 TL</p>`, [][3]string{nurse}},
		"card in a link":       {`<a href="` + r31cLI + `"><table><tr><td><p>Nurse</p><p>Acme Hospital · Istanbul, Turkey</p></td></tr></table></a>`, [][3]string{nurse}},
		"card, employer first": {`<a href="` + r31cGD + `"><div><span>Acme Hospital</span> <span>4.1 ★</span></div><div>Nurse</div><div>Istanbul, Turkey</div><div>$40K</div></a>`, [][3]string{nurse}},
		"button":               {`<h3>Nurse</h3><p>Acme Hospital</p><p>Istanbul, Turkey</p><a href="` + r31cLI + `">Hemen Başvur</a><h3>Head Nurse</h3><p>Beta Clinic</p><p>Ankara</p><a href="` + r31cLI2 + `">İlana Başvur</a>`, [][3]string{nurse, head}},
		// These were right before and stay so.
		"dash in the company":  {`<a href="` + r31cIN + `">Nurse</a><p>Acme - Health Services</p><p>10115 Berlin</p>`, [][3]string{{"Nurse", "Acme - Health Services", "10115 Berlin"}}},
		"parts of a title":     {`<a href="` + r31cLI + `"><b>Head</b> <span>Nurse</span></a><p>Beta Clinic</p><p>Ankara</p>`, [][3]string{head}},
		"company with a digit": {`<a href="` + r31cLI + `">Nurse</a><p>3M</p><p>Ankara</p>`, [][3]string{{"Nurse", "3M", "Ankara"}}},
	} {
		ms, err := ParseInput([]byte(c.body))
		if err != nil {
			t.Fatal(err)
		}
		got := Extract(ms)
		if len(got) != len(c.want) {
			t.Errorf("%s: %d jobs, want %d", name, len(got), len(c.want))
			continue
		}
		for i, g := range got {
			if ([3]string{g.Title, g.Company, g.Location}) != c.want[i] {
				t.Errorf("%s: %q, %q, %q, want %q", name, g.Title, g.Company, g.Location, c.want[i])
			}
		}
	}
}

// The links the site itself uses (see internal/youthall/testdata/sitemap_jobs.xml).
func TestBughuntR31CYouthallLinks(t *testing.T) {
	ids := map[string]bool{}
	for _, u := range []string{"https://www.youthall.com/tr/Shell/it-infrastructure-internship_1330/?utm_source=mail", "https://www.youthall.com/tr/BurganBank/hukuk-stajyeri_75/", "https://www.youthall.com/tr/LCWaikiki/lcw-dream_75/"} {
		l, ok := Classify(u)
		if !ok || l.Site != SiteYouthall || ids[l.ID] {
			t.Errorf("%s: %+v %v", u, l, ok)
		}
		ids[l.ID] = true
	}
	if l, ok := Classify("https://www.youthall.com/tr/internships/yazilim_12/"); !ok || l.ID != "yazilim_12" {
		t.Errorf("old form: %+v %v", l, ok)
	}
	for _, u := range []string{"https://www.youthall.com/tr/Shell/", "https://www.youthall.com/tr/events/hackathon-2027/", "https://www.youthall.com/tr/yetenek-programlari/henkel-step-up-program/"} {
		if l, ok := Classify(u); ok {
			t.Errorf("%s: %+v", u, l)
		}
	}
}
