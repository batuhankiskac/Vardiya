package profile

import (
	"context"
	"strings"
	"testing"
)

func TestR87ALinks(t *testing.T) {
	for _, c := range []struct {
		name, have, cv, ans string
		want                int
	}{
		{"same twice, two labels", "", "linkedin.com/in/ada www.linkedin.com/in/ada/", `{"label":"LinkedIn","url":"linkedin.com/in/ada"},{"label":"Web","url":"www.linkedin.com/in/ada/"}`, 1},
		{"other label", "https://www.linkedin.com/in/ada/", "LinkedIn: linkedin.com/in/ada", `{"label":"Profil","url":"linkedin.com/in/ada"}`, 0},
		{"upper case", "https://github.com/ada", "HTTPS://WWW.GITHUB.COM/ADA", `{"label":"GitHub","url":"HTTPS://WWW.GITHUB.COM/ADA"}`, 0},
		{"query differs", "https://x.example.com/?p=1", "x.example.com/?p=2", `{"label":"W","url":"x.example.com/?p=2"}`, 1},
		{"query same", "https://x.example.com/?p=1", "x.example.com/?p=1", `{"label":"W","url":"x.example.com/?p=1"}`, 0},
		{"fragment", "https://ada.example.com/#a", "ada.example.com/#b", `{"label":"W","url":"ada.example.com/#b"}`, 1},
		{"copied from the browser", "https://www.linkedin.com/in/ada/?originalSubdomain=tr", "linkedin.com/in/ada", `{"label":"LinkedIn","url":"linkedin.com/in/ada"}`, 0},
		{"country subdomain", "https://tr.linkedin.com/in/ada", "linkedin.com/in/ada", `{"label":"LinkedIn","url":"linkedin.com/in/ada"}`, 0},
	} {
		cur := New()
		cur.Basics.Name = "Ada Örnek"
		if c.have != "" {
			cur.Basics.Links = []Link{{Label: "LinkedIn", URL: c.have}}
		}
		p, err := ProposeFromCV(context.Background(), fakeRunner{`{"basics":{"name":"Ada Örnek","links":[` + c.ans + `]},"education":[],"experience":[],"projects":[],"skills":[],"languages":[],"certifications":[]}`}, cur, "Ada Örnek\n"+c.cv+"\nHemşire, Örnek Hastanesi 2020 - 2022\n"+strings.Repeat("Yoğun bakımda hasta takibi yaptım. ", 12))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, x := range p.Changes {
			if strings.Contains(x.Payload, `"link"`) {
				n++
			}
		}
		if n != c.want {
			t.Errorf("%s: %d offered, want %d (dropped %d)", c.name, n, c.want, p.Dropped)
		}
	}
}
