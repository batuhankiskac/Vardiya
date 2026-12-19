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
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/procutil"
	"math"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

// Pages returns the number of pages.
func Pages(data []byte) (int, error) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, err
	}
	return r.NumPage(), nil
}

// Extract returns the text in reading order and the method used
// ("pdftotext" or "go-pdf").
func Extract(ctx context.Context, data []byte) (text, method string, err error) {
	if p, lerr := exec.LookPath("pdftotext"); lerr == nil {
		if t, perr := viaPdftotext(ctx, p, data); perr == nil && strings.TrimSpace(t) != "" {
			return t, "pdftotext", nil
		}
	}
	t, err := viaGo(data)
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
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for i := 1; i <= r.NumPage(); i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		var prevY float64
		first := true
		for _, t := range p.Content().Text {
			tol := t.FontSize * 0.4
			if tol < 1 {
				tol = 1
			}
			if !first && math.Abs(t.Y-prevY) > tol {
				sb.WriteString("\n")
			}
			// The reader decodes the zero-width glyphs Typst places at run
			// boundaries as U+FFFD; they are not text.
			sb.WriteString(strings.ReplaceAll(t.S, "\uFFFD", ""))
			prevY, first = t.Y, false
		}
		sb.WriteString("\n")
	}
	if strings.TrimSpace(sb.String()) == "" {
		return "", i18n.NewError("pdftext.couldNotExtractTextFrom")
	}
	return sb.String(), nil
}
