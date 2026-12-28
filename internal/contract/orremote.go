package contract

import (
	"regexp"
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

const remoteWord = `\b(?:remote|uzaktan|evden|home ?office|wfh)\b`

// reOrRemote (folded): remote work is a choice, as in "İstanbul / Remote". "İstanbul
// (Uzaktan)" is a remote job of an employer there.
var reOrRemote = regexp.MustCompile(`(?:[/;|]|\b(?:or|veya|ya da|oder))\s*(?:fully )?` + remoteWord + `|` + remoteWord + `\s*(?:[/;|]|(?:or|veya|ya da|oder|is possible|possible|optional|moglich|mumkun|opsiyonel|imkan\w*)\b)`)

var (
	rePlaceSep = regexp.MustCompile(`[/;|,()\[\]·•–—]| - |\b(?:or|veya|ya da|oder)\b`)
	// reNoTown: what such a text says beside places.
	reNoTown = regexp.MustCompile(remoteWord + `|\b(?:fully|is|possible|optional|moglich|mumkun|opsiyonel|imkan\w*|hybrid|hibrit|onsite|on site|office|ofis\w*|full time|part time|tam zamanli|yari zamanli|contract|eu|emea|europe|avrupa|global|worldwide|anywhere|dach|apac|latam|americas|utc|gmt|cet|time ?zone)\b`)
)

// TownOrRemote reports a location text that leaves the choice between a town (or a region)
// and remote work. "Germany / Remote" names no town. The store's place filter asks it too.
func TownOrRemote(location string) bool {
	f := textnorm.Fold(location)
	if !reOrRemote.MatchString(f) {
		return false
	}
	return slices.ContainsFunc(rePlaceSep.Split(f, -1), func(s string) bool {
		k := textnorm.Key(reNoTown.ReplaceAllString(s, " "))
		return len(strings.ReplaceAll(k, " ", "")) > 1 && (len(PartsOf(k)) > 0 || WholeCountry(k, "") == "" && CountryNamed(k) == "" && !slices.Contains(model.Nationwide, k))
	})
}
