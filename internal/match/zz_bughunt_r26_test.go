package match

import (
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

func TestBughuntR26EnglishDetail(t *testing.T) {
	i18n.SetCurrent("en")
	defer i18n.SetCurrent("tr")
	j := model.Job{}
	j.Requirements.Languages = []string{"English B2"}
	for _, u := range HardFilters(profile.New(), j, time.Now()).Unknown {
		if u.Filter == FilterLanguage && u.Detail != i18n.L("match.filter.noLanguages") {
			t.Error(u.Detail)
		}
	}
}
