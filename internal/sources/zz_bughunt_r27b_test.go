package sources

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// The files are read before the UI language is known, and it can change.
func TestBughuntR27BDeclErrorFollowsLanguage(t *testing.T) {
	old := i18n.Current()
	defer i18n.SetCurrent(old)
	dir := t.TempDir()
	good := "id: demo\nname: Demo\nkind: rss\nrequest: {url: https://example.com/feed}\nfields: {title: title, url: link}\n"
	for name, body := range map[string]string{
		"a.yaml": good, "b.yaml": good, // the id is in use
		"c.yaml": strings.Replace(good, "name: Demo\n", "", 1),
		"d.yaml": "id: [",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	i18n.SetCurrent(i18n.TR)
	cat := LoadDeclared(nil, dir)
	for lang, want := range map[string][]string{
		i18n.EN: {"", "is already used by a.yaml", "name is required", "invalid YAML"},
		i18n.TR: {"", "tarafından kullanılıyor", "name gerekli", "YAML"},
	} {
		i18n.SetCurrent(lang)
		for i, e := range cat.List() {
			if (e.Error == "") != (want[i] == "") || !strings.Contains(e.Error, want[i]) {
				t.Errorf("%s %s: %q, want %q", lang, e.File, e.Error, want[i])
			}
		}
	}
}

// Four roles in two cities are eight phrases; the cap dropped the last role.
func TestBughuntR27BEveryRoleIsSearched(t *testing.T) {
	roles := []string{"Hemşire", "Ebe", "Paramedik", "Sağlık Teknikeri"}
	got := QueriesFromProfile(roles, []string{"İstanbul", "Ankara"})
	for _, r := range roles {
		if !slices.ContainsFunc(got, func(q string) bool { return strings.HasPrefix(q, r) }) {
			t.Errorf("%q is never searched: %v", r, got)
		}
	}
	// What fits stays narrow; a repeated role or city does not count.
	for _, c := range []struct {
		roles, cities []string
		n             int
	}{
		{roles[:3], []string{"İstanbul", "Ankara"}, 6},
		{[]string{"Ebe", "ebe", "EBE", "Hemşire"}, []string{"İstanbul", "Ankara"}, 4},
		{roles, []string{"İstanbul"}, 4},
		{roles, []string{"İstanbul", "istanbul"}, 4},
	} {
		got := QueriesFromProfile(c.roles, c.cities)
		if len(got) != c.n || slices.ContainsFunc(got, func(q string) bool { return !strings.Contains(q, "İstanbul") && !strings.Contains(q, "Ankara") }) {
			t.Errorf("%v in %v: %v", c.roles, c.cities, got)
		}
	}
}
