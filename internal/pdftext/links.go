package pdftext

import (
	"bytes"

	"github.com/ledongthuc/pdf"
)

// maxLinks bounds the addresses Links returns.
const maxLinks = 50

// Links returns the addresses behind words and pictures of a document. What cannot be read
// is left out: the text is what matters.
func Links(data []byte) (out []string) {
	defer func() { _ = recover() }() // the reader panics on malformed input
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil
	}
	pages, err := pageTree(r)
	if err != nil || len(pages) > maxExtractPages {
		return nil
	}
	for _, p := range pages {
		annots := p.Key("Annots")
		for i := range min(annots.Len(), 1000) {
			if a := annots.Index(i).Key("A"); annots.Index(i).Key("Subtype").Name() == "Link" && a.Key("S").Name() == "URI" {
				if out = append(out, a.Key("URI").RawString()); len(out) == maxLinks {
					return out
				}
			}
		}
	}
	return out
}
