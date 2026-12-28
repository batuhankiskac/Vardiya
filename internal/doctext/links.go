package doctext

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"regexp"
	"strings"
)

// A CV says "LinkedIn" and has the address behind the word: the profile needs the address.

var reLineBreak = regexp.MustCompile(`\s*\n\s*`)

var reFieldLink = regexp.MustCompile(`^\s*HYPERLINK\s+"([^"]+)"`)

// linkTargets are the addresses of the links of one part of a .docx file by their id.
func linkTargets(parts []*zip.File, part string) map[string]string {
	name := path.Dir(part) + "/_rels/" + path.Base(part) + ".rels"
	for _, f := range parts {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil
		}
		defer rc.Close()
		var rels struct {
			Relationship []struct {
				ID     string `xml:"Id,attr"`
				Type   string `xml:"Type,attr"`
				Target string `xml:"Target,attr"`
			}
		}
		if xml.NewDecoder(io.LimitReader(rc, maxDocxEdgeBytes)).Decode(&rels) != nil {
			return nil // the text is what matters
		}
		out := map[string]string{}
		for _, r := range rels.Relationship {
			if strings.HasSuffix(r.Type, "/hyperlink") {
				out[r.ID] = r.Target
			}
		}
		return out
	}
	return nil
}

// bareAddress is an address the way people write it: without scheme, "www." and slash.
func bareAddress(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), ""))
	for _, p := range []string{"https://", "http://", "mailto:", "www."} {
		s = strings.TrimPrefix(s, p)
	}
	s, _, _ = strings.Cut(s, "?subject=")
	return strings.TrimRight(s, "/")
}

// shows tells whether the text has this very address, not a longer one ("github.com/ada/shop"
// or "ada@ada.dev" for "ada.dev"); it may be broken over two lines.
func shows(text, bare string) bool {
	re, err := regexp.Compile(`(?:^|[^a-z0-9@._-]|www\.)` + regexp.QuoteMeta(bare) + `/?(?:$|[^a-z0-9/_~%.-]|\.(?:\s|$))`)
	if err != nil {
		return true
	}
	text = strings.ToLower(text)
	return re.MatchString(text) || re.MatchString(reLineBreak.ReplaceAllString(text, ""))
}

// hiddenAddress is the address of a link that its text does not show, "" for none.
func hiddenAddress(target, text string) string {
	target = strings.TrimSpace(target)
	low := strings.ToLower(target)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "mailto:") || strings.ContainsAny(target, " \n") {
		return ""
	}
	bare := bareAddress(target)
	if bare == "" || shows(text, bare) {
		return ""
	}
	if strings.HasPrefix(low, "mailto:") {
		return bare
	}
	return target
}

// withLinks adds the addresses of a PDF that its text does not show, at the end: where on
// the page a link stands is not known to the text.
func withLinks(text string, targets []string) string {
	var b strings.Builder
	b.WriteString(text)
	for _, t := range targets {
		if a := hiddenAddress(t, b.String()); a != "" {
			b.WriteString("\n" + a)
		}
	}
	return b.String()
}
