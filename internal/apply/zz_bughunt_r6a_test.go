package apply

import (
	"github.com/batuhankiskac/vardiya/internal/profile"
	"testing"
)

func TestBughuntR6ABinSuffix(t *testing.T) {
	p, lx := fixtureProfile(t)
	p.Experience[0].Bullets[0].Text = "Günde 10 bin kullanıcıya hizmet veren ekranları tasarladı."
	for _, s := range []string{"Günde 10 binden fazla kullanıcıya hizmet veren ekranları tasarladı.", "Günde 10 bine yakın kullanıcıya hizmet veren ekranları tasarladı."} {
		if fl := Check(lx, s, bulletCorpus(p, "exp.atolye.b1")); HasErrors(fl) {
			t.Errorf("%q rejected: %+v", s, fl)
		}
	}
}

func TestBughuntR6ALinkWithoutScheme(t *testing.T) {
	p, lx := fixtureProfile(t)
	p.Basics.Links = []profile.Link{{Label: "LinkedIn", URL: "https://www.linkedin.com/in/ayse-yilmaz-48291367/"}}
	c := corpusFor(p, []string{"exp.atolye.b1"}, basicsTexts(p))
	c.ContactIsSource = true
	for _, f := range Check(lx, "Profilim: linkedin.com/in/ayse-yilmaz-48291367", c) {
		if f.Kind == FlagNumber {
			t.Errorf("own link flagged: %+v", f)
		}
	}
}
