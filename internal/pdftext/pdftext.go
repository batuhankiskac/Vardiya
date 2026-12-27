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
	// maxExtractTime bounds the work on one file, as for pdftotext: a small file
	// can draw forms in forms without end.
	maxExtractTime = 30 * time.Second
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

// ErrProtected is returned for a file that opens with a password only, or whose
// encryption the reader does not know.
var ErrProtected = i18n.NewError("pdftext.protected")

// Extract returns the text in reading order and the method used
// ("pdftotext" or "go-pdf").
func Extract(ctx context.Context, data []byte) (text, method string, err error) {
	return extract(ctx, data)
}

// ExtractRendered is Extract for a CV we rendered ourselves, whose content
// stream is already in reading order. pdftotext is told to keep that order
// (-raw): its layout analysis, right for unknown multi-column files, reads the
// right-aligned dates as a column of their own and moves some of them to the
// end of the document.
func ExtractRendered(ctx context.Context, data []byte) (text, method string, err error) {
	return extract(ctx, data, "-raw")
}

func extract(ctx context.Context, data []byte, flags ...string) (text, method string, err error) {
	if p, lerr := exec.LookPath("pdftotext"); lerr == nil {
		if t, perr := viaPdftotext(ctx, p, data, flags...); perr == nil && strings.TrimSpace(t) != "" {
			return t, "pdftotext", nil
		}
	}
	t, err := viaGoContext(ctx, data)
	return t, "go-pdf", err
}

func viaPdftotext(ctx context.Context, bin string, data []byte, flags ...string) (string, error) {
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
	ctx, cancel := context.WithTimeout(ctx, maxExtractTime)
	defer cancel()
	out, err := procutil.Quiet(exec.CommandContext(ctx, bin, append(flags, "-enc", "UTF-8", f.Name(), "-")...)).Output()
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
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, maxExtractTime)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			text, err = "", fmt.Errorf("pdftext: malformed PDF: %v", r)
			if parent.Err() != nil {
				err = parent.Err()
			} else if ctx.Err() != nil {
				err = i18n.NewError("pdftext.couldNotExtractTextFrom")
			}
		}
		if err != nil && strings.Contains(err.Error(), "encrypt") {
			err = ErrProtected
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
	budget, forms := int64(maxContent), int64(maxContent) // pages can share one stream
	for _, pv := range pages {
		if err := ctx.Err(); err != nil {
			panic(err)
		}
		if !contentFits(pv.Key("Contents"), &budget) {
			return "", i18n.NewError("pdftext.couldNotExtractTextFrom")
		}
		pageText(ctx, &sb, pv, &forms)
		sb.WriteString("\n")
	}
	if err := parent.Err(); err != nil { // it can end inside the last form
		return "", err
	}
	if strings.TrimSpace(sb.String()) == "" {
		return "", i18n.NewError("pdftext.couldNotExtractTextFrom")
	}
	return sb.String(), nil
}

// Bounds for the unpacked drawing operators of one page (or form) and of all. The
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
