package apply

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Round 74, reviewer B. An experience copied and changed by hand in profile.yaml keeps
// the id of the first one. The CV must not claim the work at one employer for the other.
func TestR74BCopiedExperienceKeepsItsOwnBullets(t *testing.T) {
	for _, c := range []struct{ name, id2, bul2 string }{
		{"both ids copied", "exp.migros", "exp.migros.b1"},
		{"only the item id copied", "exp.migros", "exp.cafe.b1"},
		{"control: own ids", "exp.cafe", "exp.cafe.b1"},
		{"control: no ids, the app gives them", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ln := func(k, v string) string {
				if v == "" {
					return ""
				}
				return k + ": " + v + ", "
			}
			p, err := profile.Parse(`basics: {name: Ada Yılmaz}
experience:
  - {id: exp.migros, company: Migros, role: Kasiyer, start: "2024-01", end: "2024-12", bullets: [{id: exp.migros.b1, text: Kasada günlük hesabı kapattım}]}
  - {` + ln("id", c.id2) + `company: Kafe Nero, role: Garson, start: "2025-01", bullets: [{` + ln("id", c.bul2) + `text: Masalara servis yaptım}]}
`)
			if err != nil {
				t.Fatal(err)
			}
			app := Application{Lang: "tr"}
			_, order := FactIndex(p)
			for _, id := range order {
				idx, _ := FactIndex(p)
				app.Bullets = append(app.Bullets, Bullet{FactID: id, Text: idx[id].Text})
			}
			cv := BuildCVAt(p, app, time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC))
			for _, s := range cv.Sections {
				for _, e := range s.Entries {
					all := strings.Join(e.Bullets, "|")
					if e.Subtitle == "Migros" && strings.Contains(all, "servis") || e.Subtitle == "Kafe Nero" && strings.Contains(all, "Kasada") {
						t.Errorf("%s at %s: %q", e.Title, e.Subtitle, e.Bullets)
					}
					if d := slices.Compact(slices.Clone(e.Bullets)); len(d) != len(e.Bullets) {
						t.Errorf("%s at %s says it twice: %q", e.Title, e.Subtitle, e.Bullets)
					}
				}
			}
		})
	}
}
