package autopilot

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// A Turkish profile and an English posting share no word; the posting of the
// wanted occupation was dropped for good.
func TestBughuntR38BOtherLanguage(t *testing.T) {
	e := newEnv(t)
	p := profile.New()
	p.Basics.Name = "Deneme Kişi"
	p.Skills = []profile.SkillGroup{{Name: "Beceriler", Items: []profile.Skill{{Name: "Hasta bakımı"}, {Name: "Damar yolu açma"}}}}
	p.Preferences.TargetRoles, p.Preferences.CareerStage = []string{"Hemşire"}, "experienced"
	profile.Normalize(p)
	e.prof = p
	e.enable(Settings{MaxExtractPerDay: 40, MaxRerankPerDay: 15, RerankTopK: 10, Notify: true})
	job := func(title, role, text string) model.Job {
		return mkJob(title, "Acme", "İstanbul", model.EmploymentFullTime, role, text)
	}
	e.seed("2026-12-16T06:30:00Z", job("Registered Nurse", "healthcare", "Care for patients on our ward."),
		job("Hemşire", "healthcare", "Hastanemize hemşire arıyoruz."), job("Truck Driver", "manufacturing-trades", "Deliveries in the city."))
	e.mustRun("fetch")
	for title, want := range map[string]string{"Registered Nurse": StageExtracting, "Hemşire": StageExtracting, "Truck Driver": StageSkipped} {
		if s := e.stage(title); s != want {
			t.Errorf("%s: %s, want %s", title, s, want)
		}
	}
}
