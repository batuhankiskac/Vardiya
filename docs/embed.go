// Package docs embeds the example profiles so tests and the UI can load them.
package docs

import (
	"embed"
	"path"
	"sort"
	"strings"
)

// ExampleProfile is the fictional profile shipped for tests and demos (a
// computer-engineering student looking for an internship).
//
//go:embed profile.example.yaml
var ExampleProfile string

//go:embed examples/*.yaml
var examplesFS embed.FS

// ExampleNames lists the extra fictional example profiles by name
// ("accountant", "nurse" ...), from docs/examples/profile.<name>.yaml.
// "student" is ExampleProfile.
func ExampleNames() []string {
	entries, _ := examplesFS.ReadDir("examples")
	out := []string{"student"}
	for _, e := range entries {
		n := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "profile."), ".yaml")
		if n != "" && n != e.Name() {
			out = append(out, n)
		}
	}
	sort.Strings(out[1:])
	return out
}

// Example returns the YAML of a named example ("student" or "" = ExampleProfile).
func Example(name string) (string, bool) {
	if name == "" || name == "student" {
		return ExampleProfile, true
	}
	b, err := examplesFS.ReadFile(path.Join("examples", "profile."+name+".yaml"))
	if err != nil {
		return "", false
	}
	return string(b), true
}
