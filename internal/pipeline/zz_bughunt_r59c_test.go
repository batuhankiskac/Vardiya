// file: internal/pipeline/zz_bughunt_r59c_test.go
package pipeline

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r59cPage(h1, text string) string {
	return `<head><title>` + h1 + ` | Acme</title></head><main><h1>` + h1 + `</h1><p>` + strings.Repeat(text, 6) + `</p></main>`
}

// A saved job added by hand is overwritten by whatever its address shows later:
// a login wall, a "taken down" notice, or the next posting of a site whose
// address does not change (ASP.NET, Taleo).
func TestR59CManualJobIsNotReplacedByAnotherPage(t *testing.T) {
	const link = "https://kariyer.acme.com/IlanDetay.aspx"
	const nurse = "Gece vardiyasında hasta bakımı yapacak hemşire arıyoruz. "
	for name, c := range map[string]struct {
		html, title, text string
	}{
		"control: the same page":       {r59cPage("Hemşire", nurse), "Hemşire", "hasta bakımı"},
		"control: the title is edited": {r59cPage("Servis Hemşiresi", nurse), "Servis Hemşiresi", "hasta bakımı"},
		"another posting":              {r59cPage("Muhasebe Uzmanı", "Ön muhasebe kayıtlarını tutacak uzman arıyoruz. "), "Hemşire", "hasta bakımı"},
		"login wall":                   {r59cPage("Oturum aç", "Devam etmek için oturum açın, robot olmadığınızı doğrulayın. "), "Hemşire", "hasta bakımı"},
		"posting taken down":           {r59cPage("İlan yayından kaldırıldı", "Aradığınız ilan yayında değil, diğer ilanlara göz atın. "), "Hemşire", "hasta bakımı"},
	} {
		t.Run(name, func(t *testing.T) {
			p, st := setup(t, &fakeLLM{})
			a, err := p.AddPage(t.Context(), link, r59cPage("Hemşire", nurse))
			if err != nil || !a.Created {
				t.Fatalf("%+v %v", a, err)
			}
			if err := st.SetUserState(t.Context(), a.JobID, model.StateSaved); err != nil {
				t.Fatal(err)
			}
			_, _ = p.AddPage(t.Context(), link, c.html) // a refusal would be fine too
			j, err := st.GetJob(t.Context(), a.JobID)
			if err != nil {
				t.Fatal(err)
			}
			if j.Title != c.title || !strings.Contains(j.DescriptionText, c.text) || j.UserState != model.StateSaved {
				t.Errorf("the saved job is now %q (%s): %.60q", j.Title, j.UserState, j.DescriptionText)
			}
		})
	}
}
