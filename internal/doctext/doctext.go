// Package doctext turns a CV file (PDF, DOCX or plain text) into plain text
// for the CV import. It has no heavy dependencies: PDF goes through
// internal/pdftext, DOCX is read with archive/zip + encoding/xml.
package doctext

import (
	"path"
	"sort"

	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"golang.org/x/text/encoding/charmap"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/pdftext"
)

// MaxFileBytes bounds the size of a CV file the importer accepts.
const MaxFileBytes = 15 << 20

// maxDocXMLBytes bounds the uncompressed word/document.xml (zip bomb guard).
const maxDocXMLBytes = 50 << 20

// ErrUnsupported is returned for file types the importer cannot read. The
// message is user-facing Turkish.
var ErrUnsupported = i18n.NewError("doctext.thisFileTypeCannotBe")

// Extract returns the plain text of a CV file and the method used
// ("pdftotext", "go-pdf", "docx" or "text"). The type is chosen by the file
// extension, falling back to content sniffing (PDF magic, zip magic).
func Extract(ctx context.Context, name string, data []byte) (text, method string, err error) {
	if len(data) == 0 {
		return "", "", i18n.NewError("doctext.theFileIsEmpty")
	}
	if len(data) > MaxFileBytes {
		return "", "", i18n.NewError("doctext.theFileIsTooLarge", MaxFileBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case ext == ".pdf" || bytes.HasPrefix(data, []byte("%PDF")):
		t, m, err := pdftext.Extract(ctx, data)
		if err != nil {
			var known *i18n.Error
			if !errors.As(err, &known) && ctx.Err() == nil { // English words of the reader
				slog.Warn("cv pdf", "err", err)
				err = i18n.NewError("doctext.pdfIsDamaged")
			}
			return "", m, fmt.Errorf(i18n.L("doctext.couldNotReadThePdf"), err)
		}
		return clean(withLinks(t, pdftext.Links(data))), m, nil
	case ext == ".docx" || (ext == "" && bytes.HasPrefix(data, []byte("PK\x03\x04"))):
		t, err := Docx(data)
		if err != nil {
			return "", "docx", err
		}
		return clean(t), "docx", nil
	case ext == ".doc":
		return "", "", i18n.NewError("doctext.theOldDocFormatCannot")
	case ext == ".txt" || ext == ".md" || ext == ".text" || ext == "":
		return clean(decodeText(data)), "text", nil
	}
	return "", "", ErrUnsupported
}

// Docx extracts the text of a .docx file, page headers first and page
// footers last (CVs often keep the name and contact line there): paragraphs become lines,
// tabs and breaks are kept, table cells are separated by tabs.
func Docx(data []byte) (string, error) {
	if bytes.HasPrefix(data, []byte("\xD0\xCF\x11\xE0")) { // Word wraps a file with a password in the old format
		return "", i18n.NewError("doctext.docxIsProtected")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", i18n.NewError("doctext.couldNotOpenTheDocx")
	}
	var doc *zip.File
	var headers, footers []*zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			doc = f
		} else if ok, _ := path.Match("word/header*.xml", f.Name); ok {
			headers = append(headers, f)
		} else if ok, _ := path.Match("word/footer*.xml", f.Name); ok {
			footers = append(footers, f)
		} else if ok, _ := path.Match("word/document*.xml", f.Name); ok && doc == nil {
			doc = f // some exports number the main part
		}
	}
	if doc == nil {
		return "", i18n.NewError("doctext.noDocumentTextFoundIn")
	}
	body, err := docxPart(zr.File, doc, maxDocXMLBytes)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{} // first page, odd and even headers repeat each other
	edges := func(files []*zip.File) string {
		sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
		var out strings.Builder
		for _, h := range files[:min(len(files), maxDocxEdges)] {
			t, err := docxPart(zr.File, h, maxDocxEdgeBytes)
			if err != nil {
				continue // the body is what matters
			}
			if k := strings.TrimSpace(t); k != "" && !seen[k] {
				seen[k] = true
				out.WriteString(k + "\n")
			}
		}
		return out.String()
	}
	return edges(headers) + body + edges(footers), nil
}

// Limits for the headers and for the footers of a document.
const (
	maxDocxEdges     = 24
	maxDocxEdgeBytes = 2 << 20
)

func docxPart(parts []*zip.File, f *zip.File, limit int64) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	return docxBody(io.LimitReader(rc, limit), linkTargets(parts, f.Name))
}

// docxBody walks WordprocessingML tokens. Only the "w" namespace elements
// matter: t (text), tab, br/cr (line break), p (paragraph end), tc (cell end), and the
// links, whose addresses are in targets or in the code of a field.
func docxBody(r io.Reader, targets map[string]string) (string, error) {
	const transitional = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	const strict = "http://purl.oclc.org/ooxml/wordprocessingml/main" // "Strict Open XML Document"
	dec := xml.NewDecoder(r)
	var b bytes.Buffer
	inText := false
	type link struct {
		target string
		from   int // where its text starts
		pics   int
	}
	var links, fields []link
	code, inCode := "", false
	pics := 0
	var last link // the one that ended last, and where its text and its address end
	var textEnd, end int
	open := func(target string) link { return link{target, b.Len(), pics} }
	closeLast := func(open *[]link) {
		if n := len(*open); n > 0 {
			l := (*open)[n-1]
			*open = (*open)[:n-1]
			last, textEnd = l, b.Len()
			// Without a text or a picture it was deleted, with the changes tracked.
			if a := hiddenAddress(l.target, string(b.Bytes()[l.from:])); a != "" && (textEnd > l.from || pics > l.pics) {
				b.WriteString(" (" + a + ")")
			}
			end = b.Len()
		}
	}
	attr := func(t xml.StartElement, name string) string {
		for _, a := range t.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
		return ""
	}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", i18n.NewError("doctext.couldNotReadTheDocx")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			// A text box is stored twice, for new and for old readers.
			if t.Name.Local == "Fallback" && t.Name.Space == "http://schemas.openxmlformats.org/markup-compatibility/2006" {
				if err := dec.Skip(); err != nil {
					return "", i18n.NewError("doctext.couldNotReadTheDocx")
				}
				continue
			}
			if t.Name.Space != transitional && t.Name.Space != strict {
				continue
			}
			switch t.Name.Local {
			case "txbxContent": // a text box stands inside the paragraph it is anchored to
				b.WriteByte('\n')
			case "moveFrom": // tracked: the text stands at its new place as well
				if err := dec.Skip(); err != nil {
					return "", i18n.NewError("doctext.couldNotReadTheDocx")
				}
			case "t":
				inText = true
			case "hyperlink":
				l := open(targets[attr(t, "id")])
				if l.target != "" && l.target == last.target && b.Len() == end { // one link stored as two
					b.Truncate(textEnd)
					l = last
				}
				links = append(links, l)
			case "drawing", "pict", "object":
				pics++
			case "instrText":
				inCode = true
			case "fldChar":
				switch attr(t, "fldCharType") {
				case "begin":
					fields, code = append(fields, open("")), ""
				case "separate":
					if m := reFieldLink.FindStringSubmatch(code); m != nil && len(fields) > 0 {
						fields[len(fields)-1] = open(m[1])
					}
				case "end":
					closeLast(&fields)
				}
			case "tab", "ptab": // ptab: the columns of Word's own page headers
				b.WriteByte('\t')
			case "noBreakHyphen":
				b.WriteByte('-')
			case "br", "cr":
				b.WriteByte('\n')
			}
		case xml.EndElement:
			if t.Name.Space != transitional && t.Name.Space != strict {
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = false
			case "instrText":
				inCode = false
			case "hyperlink":
				closeLast(&links)
			case "p":
				b.WriteByte('\n')
			case "tc":
				b.WriteByte('\t')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			} else if inCode {
				code += string(t)
			}
		}
	}
	return b.String(), nil
}

// decodeText handles UTF-8 (with or without BOM) and UTF-16 with a BOM,
// which is what Windows Notepad writes as "Unicode".
func decodeText(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return utf16(data[2:], false)
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return utf16(data[2:], true)
	}
	if !utf8.Valid(data) {
		// Mostly UTF-8 with a damaged byte, or the "ANSI" code page Notepad uses
		// on a Turkish Windows (Windows-1254).
		multi, bad := 0, 0
		for i := 0; i < len(data); {
			r, n := utf8.DecodeRune(data[i:])
			switch {
			case r == utf8.RuneError && n <= 1:
				bad++
			case n > 1:
				multi++
			}
			i += max(n, 1)
		}
		if multi < bad {
			if s, err := charmap.Windows1254.NewDecoder().Bytes(data); err == nil {
				return strings.ReplaceAll(string(s), "\uFFFD", "")
			}
		}
		return strings.ToValidUTF8(string(data), "")
	}
	return string(data)
}

func utf16(b []byte, bigEndian bool) string {
	var sb strings.Builder
	for i := 0; i+1 < len(b); i += 2 {
		var u rune
		if bigEndian {
			u = rune(b[i])<<8 | rune(b[i+1])
		} else {
			u = rune(b[i+1])<<8 | rune(b[i])
		}
		// Surrogate pairs.
		if u >= 0xD800 && u < 0xDC00 && i+3 < len(b) {
			var lo rune
			if bigEndian {
				lo = rune(b[i+2])<<8 | rune(b[i+3])
			} else {
				lo = rune(b[i+3])<<8 | rune(b[i+2])
			}
			if lo >= 0xDC00 && lo < 0xE000 {
				sb.WriteRune(0x10000 + (u-0xD800)<<10 + (lo - 0xDC00))
				i += 2
				continue
			}
		}
		sb.WriteRune(u)
	}
	return sb.String()
}

// clean normalises line endings, trims trailing spaces on each line and
// collapses runs of more than one blank line.
func clean(s string) string {
	s = norm.NFC.String(s) // macOS writes "ü" as two characters
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, l := range lines {
		l = strings.TrimRight(l, " \t\u00a0")
		if strings.TrimSpace(l) == "" {
			blank++
			if blank > 1 {
				continue
			}
			l = ""
		} else {
			blank = 0
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
