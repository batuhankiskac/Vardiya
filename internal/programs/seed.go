package programs

import (
	"cmp"
	_ "embed"
	"fmt"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

//go:embed seed.yaml
var seedYAML []byte

// seedEntry is one seed.yaml item.
type seedEntry struct {
	Key         string   `yaml:"key"`
	Company     string   `yaml:"company"`
	Name        string   `yaml:"name"`
	Type        Type     `yaml:"type"`
	Classes     []int    `yaml:"classes"`
	NewGradOK   bool     `yaml:"new_grad_ok"`
	MinGPA      float64  `yaml:"min_gpa"`
	Departments []string `yaml:"departments"`
	Location    string   `yaml:"location"`
	StartMonth  int      `yaml:"start_month"`
	EndMonth    int      `yaml:"end_month"`
	URL         string   `yaml:"url"`
	Notes       string   `yaml:"notes"`
	NotesEN     string   `yaml:"notes_en"`
	Windows     []struct {
		Year   int    `yaml:"year"`
		Open   string `yaml:"open"`
		Close  string `yaml:"close"`
		Source string `yaml:"source"`
	} `yaml:"windows"`
}

// englishNotes maps the Turkish notes of the curated programs to the English ones;
// the database holds only the former.
var englishNotes = sync.OnceValue(func() map[string]string {
	var entries []seedEntry
	m := map[string]string{}
	if yaml.Unmarshal(seedYAML, &entries) == nil {
		for _, e := range entries {
			m[e.Notes] = e.NotesEN
		}
	}
	return m
})

// NotesIn returns the notes of p for the UI language. A user's own stay as written.
func NotesIn(lang string, p Program) string {
	if lang == i18n.EN && p.Source == SourceSeed {
		return cmp.Or(englishNotes()[p.Notes], p.Notes)
	}
	return p.Notes
}

// Seed returns the curated programs. Seed windows are always verified (they
// must come from a stated official date); unverified guesses belong in the
// month hint instead.
func Seed() ([]Program, error) {
	return parseSeed(seedYAML)
}

func parseSeed(b []byte) ([]Program, error) {
	var entries []seedEntry
	if err := yaml.Unmarshal(b, &entries); err != nil {
		return nil, fmt.Errorf("seed.yaml: %w", err)
	}
	seen := map[string]bool{}
	out := make([]Program, 0, len(entries))
	for i, e := range entries {
		switch {
		case e.Key == "" || e.Company == "" || e.Name == "" || e.URL == "":
			return nil, fmt.Errorf("seed.yaml entry %d: key, company, name and url are required", i)
		case !ValidType(e.Type):
			return nil, fmt.Errorf("seed.yaml %s: unknown type %q", e.Key, e.Type)
		case seen[e.Key]:
			return nil, fmt.Errorf("seed.yaml: duplicate key %s", e.Key)
		case e.StartMonth < 0 || e.StartMonth > 12 || e.EndMonth < 0 || e.EndMonth > 12:
			return nil, fmt.Errorf("seed.yaml %s: month out of range", e.Key)
		}
		seen[e.Key] = true
		p := Program{
			Key: e.Key, Company: e.Company, Name: e.Name, Type: e.Type, Classes: e.Classes, NewGradOK: e.NewGradOK,
			MinGPA: e.MinGPA, Departments: e.Departments, Location: e.Location, StartMonth: e.StartMonth, EndMonth: e.EndMonth,
			URL: e.URL, Source: SourceSeed, Notes: e.Notes,
		}
		for _, w := range e.Windows {
			p.Windows = append(p.Windows, Window{Year: w.Year, Open: w.Open, Close: w.Close, Confidence: Verified, Source: w.Source})
		}
		out = append(out, p)
	}
	return out, nil
}
