package match

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/roles"
)

// The reason a job was ruled out names the role category as the interface does.
func TestBughuntR34DRoleName(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	p := &profile.Profile{}
	p.Preferences.RoleCategories = []string{roles.Healthcare}
	for lang, want := range map[string]string{"tr": "Üretim ve teknik işler", "en": "Manufacturing and trades"} {
		i18n.SetCurrent(lang)
		if v, d := checkRole(p, model.Job{RoleCategory: roles.Manufacturing}); v != fail || !strings.Contains(d, want) {
			t.Errorf("%s: %v %q, want %q in it", lang, v, d, want)
		}
		for _, r := range roles.All {
			if r != roles.Other && !i18n.Has("match.role."+r) {
				t.Errorf("no name for the category %s", r)
			}
		}
	}
}
