package profile

import (
	"strings"
	"testing"
)

// Round 76, reviewer A. keepComments takes an entry removed and another one added for "changed
// in place" when the list is as long as before: the comment about the removed one stands at
// the new one. The form has no way to edit a city in place; it is always this.
// At 544c10d the comment of a city went to the end; links were wrong there too.
func TestR76ACommentOfAReplacedEntry(t *testing.T) {
	const src = `basics:
  name: Ada
  links:
    - label: GitHub
      url: https://github.com/ada
    - label: Blog # never send this one
      url: https://blog.example
preferences:
  cities:
    - Ankara
    - İzmir # my parents live there
`
	for _, c := range []struct {
		name       string
		edit       func(*Profile)
		line, note string // no line with line may have the note
		stays      string // the note has to be in the file
	}{
		{"another city", func(p *Profile) { p.Preferences.Cities = []string{"Ankara", "Bursa"} }, "Bursa", "my parents", ""},
		{"another link", func(p *Profile) {
			p.Basics.Links = append(p.Basics.Links[:1:1], Link{Label: "LinkedIn", URL: "https://linkedin.com/in/ada"})
		}, "LinkedIn", "never send", ""},
		// controls
		{"control: a city removed", func(p *Profile) { p.Preferences.Cities = []string{"Ankara"} }, "Ankara", "my parents", ""},
		{"control: a city removed and two added", func(p *Profile) { p.Preferences.Cities = []string{"Ankara", "Bursa", "Muğla"} }, "Bursa", "my parents", ""},
		{"control: first city replaced", func(p *Profile) { p.Preferences.Cities = []string{"İzmir", "Bursa"} }, "Bursa", "my parents", ""},
		{"control: only the address of a link changed", func(p *Profile) { p.Basics.Links[1].URL = "https://blog.example/ada" }, "GitHub", "never send", ""},
	} {
		out := r75aSave(t, src, c.edit)
		if strings.Count(out, c.note) != 1 {
			t.Errorf("%s: %q is there %d times", c.name, c.note, strings.Count(out, c.note))
		}
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, c.line) && strings.Contains(l, c.note) {
				t.Errorf("%s: the comment of the removed entry stands at another: %q", c.name, l)
			}
		}
	}
}

// The text of the raw tab is rendered with the comments of a text that was rendered before.
// A comment below the last entry of a list moves once more, so the two texts differ.
func TestR76ARenderedTextIsStable(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"below the last entry of a list", "basics:\n  name: Ada\nprojects:\n  - id: p\n    name: A\n    tech:\n      - Go\n      - C\n      # add Rust\n\n    start: 2024-01\n"},
		{"below the last city", "basics:\n  name: Ada\npreferences:\n  cities:\n    - Ankara\n    - İzmir\n    # maybe Bursa\n\n  remote_ok: true\n"},
		{"below the last tech of a bullet", "basics:\n  name: Ada\nprojects:\n  - id: p\n    name: A\n    bullets:\n      - id: b1\n        text: x\n        tech:\n          - Go\n          - C\n        # add Rust\n\n      - id: b2\n        text: y\n"},
		{"control: above a key", "basics:\n  # call me\n  name: Ada\n"},
		{"control: at the end", "basics:\n  name: Ada\n\n# note\n"},
	} {
		p, err := Parse(c.src)
		if err != nil {
			t.Fatal(err)
		}
		text, _ := Marshal(p)
		once := keepComments(text, c.src)
		if twice := keepComments(text, once); twice != once {
			t.Errorf("%s: rendered again it is\n%s\nnot\n%s", c.name, twice, once)
		}
	}
}
