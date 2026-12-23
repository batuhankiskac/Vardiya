package sources

import (
	"strings"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

const (
	maxProfileQueries = 6
	maxProfileCities  = 3
)

// QueriesFromProfile turns the profile's target roles and cities into search
// phrases for the keyword platforms (Kariyer.net, İŞKUR). It is pure and
// deterministic.
//
//   - With roles and at most two cities each role is searched per city
//     ("hemşire İstanbul"); with more cities, or more phrases than the cap,
//     the roles are searched alone (the city is applied later by the matcher).
//   - With only cities each city is searched alone (newest postings there).
//   - With neither it returns nil, so the adapter's generic default applies.
//
// Duplicates (case/diacritic-insensitive) and blanks are dropped and the
// result is capped at maxProfileQueries to keep a run polite.
func QueriesFromProfile(targetRoles, cities []string) []string {
	roles, cities := dedupeFolded(cleanList(targetRoles)), dedupeFolded(cleanList(cities))
	if len(cities) > maxProfileCities {
		cities = cities[:maxProfileCities]
	}
	var out []string
	switch {
	case len(roles) > 0 && (len(cities) == 1 || len(cities) == 2 && 2*len(roles) <= maxProfileQueries):
		for _, r := range roles {
			for _, c := range cities {
				out = append(out, r+" "+c)
			}
		}
	case len(roles) > 0:
		out = roles
	default:
		out = cities
	}
	out = dedupeFolded(out)
	if len(out) > maxProfileQueries {
		out = out[:maxProfileQueries]
	}
	return out
}

// SecretCVPathsFromCities returns SecretCV city listing paths
// ("is-ilanlari/ankara-is-ilanlari") for the profile's cities, preceded by the
// general listing. Cities the site does not have 404 and are skipped by the
// adapter. Returns nil when there are no usable cities.
func SecretCVPathsFromCities(cities []string) []string {
	var out []string
	for _, c := range dedupeFolded(cleanList(cities)) {
		if len(out) > maxProfileCities {
			break
		}
		slug := strings.Trim(strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return r
			}
			return '-'
		}, textnorm.Fold(c)), "-")
		for strings.Contains(slug, "--") {
			slug = strings.ReplaceAll(slug, "--", "-")
		}
		if slug != "" {
			out = append(out, "is-ilanlari/"+slug+"-is-ilanlari")
		}
	}
	if len(out) == 0 {
		return nil
	}
	return append([]string{"is-ilanlari"}, out...)
}

func cleanList(in []string) []string {
	var out []string
	for _, s := range in {
		if s = strings.Join(strings.Fields(s), " "); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func dedupeFolded(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		k := textnorm.Fold(s)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
}
