package contract

import (
	"regexp"
	"slices"
	"strings"
	"sync"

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
	reNoTown = regexp.MustCompile(remoteWord + `|\b(?:fully|is|possible|optional|moglich|mumkun|opsiyonel|imkan\w*|hybrid|hibrit|on ?site|office|ofis\w*|work|working|from|home|calisma|any|location|various|country|region` +
		`|full|part|time|tam|yari|zamanli|vollzeit|teilzeit|contract\w*|permanent|temporary|freelance\w*|intern\w*|staj\w*|donemsel|surekli|sozlesmeli|unbefristet|befristet|festanstellung|praktikum|minijob` +
		`|eu|emea|europe\w*|avrupa|global|worldwide|anywhere|international|dach|apac|latam|americas?|north america|south america|utc|gmt|cet|cest|est|edt|pst|pdt|cst|mst|bst|time ?zones?)\b`)
)

// reNumber finds the words with a digit, and a unit behind one.
var reNumber = regexp.MustCompile(`\S*\d\S*(?: (?:h|hours?|days?|std|stunden|tage?|saat|gun|per|pro|week|woche|hafta))*`)

var shortTowns = []string{"sf", "ny", "la", "of"}

// townOrRemote keeps the answers: the inbox asks for every remote job several times, and
// there are few different texts.
var townOrRemote = struct {
	sync.Mutex
	known map[string]bool
}{known: map[string]bool{}}

// TownOrRemote reports a location text that leaves the choice between a town (or a region)
// and remote work. "Germany / Remote" names no town. The store's place filter asks it too.
func TownOrRemote(location string) bool {
	townOrRemote.Lock()
	yes, ok := townOrRemote.known[location]
	townOrRemote.Unlock()
	if ok {
		return yes
	}
	yes = readTownOrRemote(location)
	townOrRemote.Lock()
	if len(townOrRemote.known) >= 20_000 {
		clear(townOrRemote.known)
	}
	townOrRemote.known[location] = yes
	townOrRemote.Unlock()
	return yes
}

func readTownOrRemote(location string) bool {
	f := textnorm.Fold(location)
	if !reOrRemote.MatchString(f) {
		return false
	}
	return slices.ContainsFunc(rePlaceSep.Split(f, -1), func(s string) bool {
		k := textnorm.Key(reNoTown.ReplaceAllString(textnorm.Key(s), " "))
		k = textnorm.Key(reNumber.ReplaceAllString(k, " "))                             // a postcode, "40h", "3 Tage", "100%"
		if len(strings.ReplaceAll(k, " ", "")) < 3 && !slices.Contains(shortTowns, k) { // "DE", "U.S."
			return false
		}
		return len(PartsOf(k)) > 0 || WholeCountry(k, "") == "" && CountryNamed(k) == "" && !slices.Contains(model.Nationwide, k)
	})
}
