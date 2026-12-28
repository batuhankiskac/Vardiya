package profile

import (
	"context"
	"strings"
	"testing"
)

// The app's own CV prints a link without scheme, "www." and the final slash
// (apply.contactLine). Reading that CV back must not offer the link once more.
func TestBughuntR86BLinkFromOwnCV(t *testing.T) {
	links := func(have, printed, answered string) []string {
		cur := New()
		cur.Basics.Name = "Ada Örnek"
		cur.Basics.Links = []Link{{Label: "LinkedIn", URL: have}}
		cv := "Ada Örnek\nada@example.com · " + printed + "\nDENEYİM\nHemşire, Örnek Hastanesi 2020 - 2022\n"
		ans := `{"basics":{"name":"Ada Örnek","links":[{"label":"LinkedIn","url":"` + answered + `"}]},"education":[],"experience":[],"projects":[],"skills":[],"languages":[],"certifications":[]}`
		prop, err := ProposeFromCV(context.Background(), fakeRunner{ans}, cur, cv)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range prop.Changes {
			if strings.Contains(c.Payload, `"link"`) && !c.Duplicate {
				out = append(out, strings.Join(c.Lines, ""))
			}
		}
		return out
	}
	for _, have := range []string{"https://www.linkedin.com/in/ada/", "https://linkedin.com/in/ada/", "https://www.linkedin.com/in/ada", "http://linkedin.com/in/ada"} {
		if got := links(have, "linkedin.com/in/ada", "linkedin.com/in/ada"); len(got) > 0 {
			t.Errorf("profile has %s, the CV prints linkedin.com/in/ada: offered again as %v", have, got)
		}
	}
	// A name with Turkish letters is printed readable (apply.shownURL).
	if got := links("https://www.linkedin.com/in/%C5%9F%C3%BCkran/", "linkedin.com/in/şükran", "linkedin.com/in/şükran"); len(got) > 0 {
		t.Errorf("escaped address offered again as %v", got)
	}
	// Controls.
	if got := links("https://linkedin.com/in/ada", "linkedin.com/in/ada", "linkedin.com/in/ada"); len(got) != 0 {
		t.Errorf("control, same link: %v", got)
	}
	if got := links("https://www.linkedin.com/in/ada/", "linkedin.com/in/ada-ornek", "linkedin.com/in/ada-ornek"); len(got) != 1 {
		t.Errorf("control, another profile page must be offered: %v", got)
	}
	if got := links("https://github.com/ada", "github.com/ada/isler", "github.com/ada/isler"); len(got) != 1 {
		t.Errorf("control, a page below must be offered: %v", got)
	}
}

// The same link typed by hand while the review was open is not added a second time.
func TestBughuntR86BLinkTypedMeanwhile(t *testing.T) {
	offered := []ImportChange{{Section: "basics", Op: OpAdd, Payload: `{"link":{"label":"LinkedIn","url":"https://linkedin.com/in/ada"}}`}}
	p := New()
	for _, c := range []struct {
		typed string
		left  int
	}{{"https://www.linkedin.com/in/ada/", 0}, {"https://linkedin.com/in/ada", 0}, {"https://linkedin.com/in/ada-ornek", 1}} {
		p.Basics.Links = []Link{{URL: c.typed}}
		if got := len(StillFits(p, offered)); got != c.left {
			t.Errorf("typed %s: %d links left to add, want %d", c.typed, got, c.left)
		}
	}
}
