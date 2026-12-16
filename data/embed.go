// Package data embeds curated data files shipped inside the binary.
package data

import (
	_ "embed"
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/batuhankiskac/vardiya/internal/model"
)

//go:embed companies.yaml
var companiesYAML []byte

type companiesFile struct {
	Companies []model.Company `yaml:"companies"`
}

// Companies parses the embedded curated company list and validates it:
// slugs must be unique and every entry needs name, ats and board.
func Companies() ([]model.Company, error) {
	return ParseCompanies(companiesYAML)
}

// ParseCompanies parses and validates a companies.yaml document.
func ParseCompanies(b []byte) ([]model.Company, error) {
	var f companiesFile
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("companies.yaml: %w", err)
	}
	seen := map[string]bool{}
	for i, c := range f.Companies {
		if c.Slug == "" || c.Name == "" || c.ATS == "" || c.Board == "" {
			return nil, fmt.Errorf("companies.yaml entry %d: slug, name, ats and board are required", i)
		}
		if seen[c.Slug] {
			return nil, fmt.Errorf("companies.yaml: duplicate slug %q", c.Slug)
		}
		seen[c.Slug] = true
		if f.Companies[i].Countries == nil {
			f.Companies[i].Countries = []string{}
		}
	}
	return f.Companies, nil
}
