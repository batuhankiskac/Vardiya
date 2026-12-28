// Package yamlone refuses YAML files with more than one document: only the first would be
// read, and what follows a "---" line would be lost without a word.
package yamlone

import (
	"errors"
	"io"

	"gopkg.in/yaml.v3"
)

// Second looks for another document that says something, after the first was decoded. It
// returns the line it begins at, 0 when there is none.
func Second(dec *yaml.Decoder) (int, error) {
	for {
		var n yaml.Node
		if err := dec.Decode(&n); errors.Is(err, io.EOF) {
			return 0, nil
		} else if err != nil {
			return 0, err
		}
		for _, c := range n.Content {
			if c.Tag != "!!null" {
				return c.Line, nil
			}
		}
	}
}
