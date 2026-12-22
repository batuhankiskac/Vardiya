// Package pdftext reads text and page counts back out of a PDF. It exists to
// verify the CV we render: what an applicant tracking system would extract.
//
// The pure-Go reader (github.com/ledongthuc/pdf, BSD-3) is always available;
// `pdftotext` (poppler) is used instead when installed because it is closer to
// what real parsers do. Method reports which one produced the text.
package pdftext

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/procutil"
	"github.com/ledongthuc/pdf"
)

const (
	// maxPageTreeDepth bounds the descent through /Kids while walking the
	// page tree; it matches the bound the reader itself uses in Page.
	maxPageTreeDepth = 1024
	// maxPageTreeNodes bounds the nodes visited while walking the page tree,
	// so a cyclic or repeatedly-referenced subtree cannot loop forever.
	maxPageTreeNodes = 1 << 16
	// maxExtractPages bounds how many pages viaGo reads. A CV is one or two
	// pages; the cap keeps a pathological file from occupying the app.
	maxExtractPages = 1000
)

// Pages returns the number of pages actually present in the page tree. The
// file-declared /Count is not trusted — it is cross-checked by walking the
// tree itself. The reader resolves objects lazily and panics on malformed
// input (e.g. an xref offset past end of file), so panics are contained and
// returned as errors.
func Pages(data []byte) (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			n, err = 0, fmt.Errorf("pdftext: malformed PDF: %v", r)
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, err
	}
	pages, err := pageTree(r)
	if err != nil {
		return 0, err
	}
	return len(pages), nil
}

// pageTree returns the real /Page leaves of the document in tree order,
// ignoring the file-declared /Count, which may lie. The walk is bounded in
// depth and node count so cyclic or DAG-shaped trees cannot loop forever.
func pageTree(r *pdf.Reader) ([]pdf.Value, error) {
	root := r.Trailer().Key("Root").Key("Pages")
	if root.IsNull() {
		return nil, fmt.Errorf("pdftext: PDF has no page tree")
	}
	var pages []pdf.Value
	nodes := 0
	var walk func(v pdf.Value, depth int) error
	walk = func(v pdf.Value, depth int) error {
		if depth > maxPageTreeDepth {
			return fmt.Errorf("pdftext: page tree deeper than %d levels", maxPageTreeDepth)
		}
		if nodes++; nodes > maxPageTreeNodes {
			return fmt.Errorf("pdftext: page tree has more than %d nodes", maxPageTreeNodes)
		}
		switch v.Key("Type").Name() {
		case "Page":
			pages = append(pages, v)
		case "Pages":
			kids := v.Key("Kids")
			for i := 0; i < kids.Len(); i++ {
				if err := walk(kids.Index(i), depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(root, 0); err != nil {
		return nil, err
	}
	return pages, nil
}

// Extract returns the text in reading order and the method used
// ("pdftotext" or "go-pdf").
func Extract(ctx context.Context, data []byte) (text, method string, err error) {
	if p, lerr := exec.LookPath("pdftotext"); lerr == nil {
		if t, perr := viaPdftotext(ctx, p, data); perr == nil && strings.TrimSpace(t) != "" {
			return t, "pdftotext", nil
		}
	}
	t, err := viaGoContext(ctx, data)
	return t, "go-pdf", err
}

func viaPdftotext(ctx context.Context, bin string, data []byte) (string, error) {
	f, err := os.CreateTemp("", "vardiya-ats-*.pdf")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := procutil.Quiet(exec.CommandContext(ctx, bin, "-enc", "UTF-8", f.Name(), "-")).Output()
	return string(out), err
}

// viaGo walks the content stream in drawing order (Typst draws in reading
// order) and starts a new line whenever the baseline moves.
func viaGo(data []byte) (string, error) {
	return viaGoContext(context.Background(), data)
}

func viaGoContext(ctx context.Context, data []byte) (text string, err error) {
	// The reader panics on malformed input — bad content-stream operators,
	// unknown filters, out-of-range xref offsets. Contain those panics as
	// errors so a corrupt file cannot crash the app.
	defer func() {
		if r := recover(); r != nil {
			text, err = "", fmt.Errorf("pdftext: malformed PDF: %v", r)
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	pages, err := pageTree(r)
	if err != nil {
		return "", err
	}
	if len(pages) > maxExtractPages {
		return "", i18n.NewError("pdftext.couldNotExtractTextFrom")
	}
	var sb strings.Builder
	budget := int64(maxContent) // pages can share one stream
	for _, pv := range pages {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if !contentFits(pv.Key("Contents"), &budget) {
			return "", i18n.NewError("pdftext.couldNotExtractTextFrom")
		}
		p := pdf.Page{V: pv}
		phantom := phantomGlyphs(p)
		var prevY float64
		first := true
		runEnd := math.NaN() // x where the last TJ array ended
		width := false       // the reader knows the glyph widths of that array
		last := ""
		texts := p.Content().Text
		for i, t := range texts {
			if ph, ok := phantom[t.Font]; ok && t.S == ph {
				// The reader's phantom glyph; see phantomGlyphs.
				runEnd = t.X
				continue
			}
			tol := t.FontSize * 0.4
			if tol < 1 {
				tol = 1
			}
			if !first && math.Abs(t.Y-prevY) > tol {
				sb.WriteString("\n")
			} else if math.Abs(t.X-runEnd) > t.FontSize*0.2 && strings.TrimSpace(t.S) != "" && strings.TrimSpace(last) != "" &&
				(width || !strings.ContainsAny(t.S, ",.;:!?)") || i+1 < len(texts) && startsWord(texts[i+1].S)) {
				// A separately placed word: files that position every word
				// themselves contain no space glyphs. For multi-byte fonts the
				// reader has no widths, so runEnd is where the array began: a
				// comma there follows the word directly, but ".NET" is a word.
				sb.WriteString(" ")
			}
			sb.WriteString(t.S)
			if !math.IsNaN(runEnd) {
				width = false // a new array starts
			}
			width = width || t.W > 0
			prevY, first, runEnd, last = t.Y, false, math.NaN(), t.S
		}
		sb.WriteString("\n")
	}
	if strings.TrimSpace(sb.String()) == "" {
		return "", i18n.NewError("pdftext.couldNotExtractTextFrom")
	}
	return sb.String(), nil
}

// Bounds for the unpacked drawing operators of one page and of all pages. The
// reader takes some hundred times their size in memory, and a small file can
// unpack to gigabytes.
const (
	maxPageContent = 4 << 20
	maxContent     = 32 << 20
)

func contentFits(c pdf.Value, budget *int64) bool {
	left := min(int64(maxPageContent), *budget)
	read := func(v pdf.Value) {
		if v.Kind() != pdf.Stream || left < 0 {
			return
		}
		rc := v.Reader()
		defer rc.Close()
		n, _ := io.Copy(io.Discard, io.LimitReader(rc, left+1))
		left -= n
		*budget -= n
	}
	if c.Kind() == pdf.Array {
		for i := 0; i < c.Len() && left >= 0; i++ {
			read(c.Index(i))
		}
	} else {
		read(c)
	}
	return left >= 0
}

func startsWord(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r)
}

// phantomGlyphs maps each base-font name on the page to the phantom glyph
// the reader emits after every TJ array: Content's TJ case ends with
// showText("\n"), which decodes the lone byte 0x0A through the font's
// encoder. Under a multi-byte cmap (Typst's Identity-H fonts) that byte
// matches no codespace range and decodes to U+FFFD; under a single-byte
// encoding it decodes to "\n". The phantom is not text and is dropped — but
// only the phantom: a glyph that genuinely fails to decode (an undefined
// byte in a single-byte encoding) also surfaces as U+FFFD and must stay
// visible so the garbled-text check in apply/ats.go can fire. (Under a
// multi-byte cmap a genuinely undecodable glyph is indistinguishable from
// the phantom in the reader's output and is dropped with it.) Fonts whose
// phantom is not a single rune are left unfiltered.
func phantomGlyphs(p pdf.Page) map[string]string {
	out := map[string]string{}
	for _, name := range p.Fonts() {
		f := p.Font(name)
		base := f.BaseFont()
		if i := strings.Index(base, "+"); i >= 0 { // subset tag, as Content strips it
			base = base[i+1:]
		}
		if ph := f.Encoder().Decode("\n"); ph != "" && utf8.RuneCountInString(ph) == 1 {
			out[base] = ph
		}
	}
	return out
}
