// Package doctext turns a CV file (PDF, DOCX or plain text) into plain text
// for the CV import. It has no heavy dependencies: PDF goes through
// internal/pdftext, DOCX is read with archive/zip + encoding/xml.
package doctext

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/pdftext"
)

// MaxFileBytes bounds the size of a CV file the importer accepts.
const MaxFileBytes = 15 << 20

// maxDocXMLBytes bounds the uncompressed word/document.xml (zip bomb guard).
const maxDocXMLBytes = 50 << 20

// ErrUnsupported is returned for file types the importer cannot read. The
// message is user-facing Turkish.
var ErrUnsupported = errors.New("bu dosya türü okunamıyor; PDF, DOCX ya da TXT seç")

// Extract returns the plain text of a CV file and the method used
// ("pdftotext", "go-pdf", "docx" or "text"). The type is chosen by the file
// extension, falling back to content sniffing (PDF magic, zip magic).
func Extract(ctx context.Context, name string, data []byte) (text, method string, err error) {
	if len(data) == 0 {
		return "", "", errors.New("dosya boş")
	}
	if len(data) > MaxFileBytes {
		return "", "", fmt.Errorf("dosya çok büyük (en fazla %d MB)", MaxFileBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case ext == ".pdf" || bytes.HasPrefix(data, []byte("%PDF")):
		t, m, err := pdftext.Extract(ctx, data)
		if err != nil {
			return "", m, fmt.Errorf("PDF okunamadı: %w", err)
		}
		return clean(t), m, nil
	case ext == ".docx" || (ext == "" && bytes.HasPrefix(data, []byte("PK\x03\x04"))):
		t, err := Docx(data)
		if err != nil {
			return "", "docx", err
		}
		return clean(t), "docx", nil
	case ext == ".doc":
		return "", "", errors.New("eski .doc biçimi okunamıyor; Word'de DOCX ya da PDF olarak kaydedip yeniden dene")
	case ext == ".txt" || ext == ".md" || ext == ".text" || ext == "":
		return clean(decodeText(data)), "text", nil
	}
	return "", "", ErrUnsupported
}

// Docx extracts the body text of a .docx file: paragraphs become lines,
// tabs and breaks are kept, table cells are separated by tabs.
func Docx(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", errors.New("DOCX dosyası açılamadı (bozuk ya da DOCX değil)")
	}
	var doc *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			doc = f
			break
		}
	}
	if doc == nil {
		return "", errors.New("DOCX içinde belge metni bulunamadı")
	}
	rc, err := doc.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	return docxBody(io.LimitReader(rc, maxDocXMLBytes))
}

// docxBody walks WordprocessingML tokens. Only the "w" namespace elements
// matter: t (text), tab, br/cr (line break), p (paragraph end), tc (cell end).
func docxBody(r io.Reader) (string, error) {
	const w = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	dec := xml.NewDecoder(r)
	var b strings.Builder
	inText := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", errors.New("DOCX belge metni okunamadı")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space != w {
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				b.WriteByte('\t')
			case "br", "cr":
				b.WriteByte('\n')
			}
		case xml.EndElement:
			if t.Name.Space != w {
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				b.WriteByte('\n')
			case "tc":
				b.WriteByte('\t')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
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
