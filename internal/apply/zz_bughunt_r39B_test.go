package apply

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// From round 38: an adjective of a country on an English profile was an invented
// language, and stars and rates passed as lengths of time.
func TestBughuntR39BCountriesAndStars(t *testing.T) {
	p := profile.New()
	p.Basics = profile.Basics{Name: "Ayşe Örnek", City: "Van"}
	p.Experience = []profile.Experience{{Company: "Globex", Role: "Export Clerk", Type: "full_time", Start: "2019-01", End: "2023-12",
		Bullets: []profile.Bullet{{Text: "Exported shoes to France, Spain, Italy and the Arab countries"}}},
		{Company: "Hooli", Role: "Clerk", Type: "full_time", Start: "2015-01", End: "2016-12"}}
	profile.Normalize(p)
	for text, want := range map[string]string{
		"I sold shoes to French, Spanish and Italian shops.": "",
		"Our Arabic customers came back.":                    "",
		"I am fluent in Swedish.":                            "error Swedish",
		"I speak Russian and Greek.":                         "error Russian; error Greek",
		"Globex'te beş yıl çalıştım.":                        "",
		"5 yıldır bu işteyim.":                               "",
		"5 yıldızlı bir otelde çalıştım.":                    "error 5",
		"Satışlarda %5 yıllık artış sağladım.":               "error 5%",
	} {
		if got := r38cFlags(p, text, ""); got != want {
			t.Errorf("%s\n got %q\nwant %q", text, got, want)
		}
	}
}
