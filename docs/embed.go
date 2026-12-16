// Package docs embeds the example profile so tests and the UI can load it.
package docs

import _ "embed"

// ExampleProfile is the fictional profile shipped for tests and demos.
//
//go:embed profile.example.yaml
var ExampleProfile string
