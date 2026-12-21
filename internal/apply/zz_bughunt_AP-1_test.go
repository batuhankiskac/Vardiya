package apply

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// AP-1 (internal/apply/ats.go:53): CheckPDF discards the error from
// pdftext.Pages (`pages, _ := pdftext.Pages(pdf)`). Pages can return an
// error for a pathological file, and whether that error reaches a wrong
// verdict depends on the extraction path:
//
//   - go-pdf path: viaGoContext runs the identical pdf.NewReader + pageTree
//     prefix on the same bytes, so a Pages error implies an Extract error
//     and CheckPDF returns early — masked on machines without poppler.
//   - pdftotext path (used whenever poppler is installed, per the pdftext
//     package contract): poppler reconstructs a broken xref by scanning the
//     raw objects and still extracts the text, while the strict go-pdf
//     reader rejects the same file. Extract then succeeds, Pages errors,
//     pages stays 0 and the `pages <= 1` check passes wrongly.
//
// This test builds a two-page PDF whose startxref deliberately points at the
// first object instead of the xref table (objects and page tree intact —
// exactly the damage class poppler documents repairing), proves that Pages
// errors on it while the same bytes with an intact startxref count 2 pages,
// and then asserts the CORRECT behavior: CheckPDF must fail closed — either
// return an error or at least not let the page-count check pass on an
// unreadable count. It fails while the error is discarded.
//
// When no real pdftotext is installed, the test puts a stub on PATH that
// emulates poppler's repair-and-extract for this fixture (ignore the xref,
// scan the raw bytes for text-show operators); when a real pdftotext exists
// it is used as-is.

type ap1Obj struct {
	num  int
	body string
}

// ap1BuildPDF builds a two-page PDF. A positive startxrefOverride replaces
// the startxref pointer with that (bogus) value; the xref table, the objects
// and the page tree stay intact.
func ap1BuildPDF(page1Lines, page2Lines []string, startxrefOverride int64) []byte {
	content := func(lines []string) string {
		var sb strings.Builder
		for _, l := range lines {
			fmt.Fprintf(&sb, "BT (%s) Tj ET\n", l)
		}
		return sb.String()
	}
	c1, c2 := content(page1Lines), content(page2Lines)
	objs := []ap1Obj{
		{1, "<< /Type /Catalog /Pages 2 0 R >>"},
		{2, "<< /Type /Pages /Kids [3 0 R 5 0 R] /Count 2 >>"},
		{3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>"},
		{4, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(c1), c1)},
		{5, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 6 0 R >>"},
		{6, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(c2), c2)},
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := map[int]int64{}
	for _, o := range objs {
		offsets[o.num] = int64(buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", o.num, o.body)
	}
	xref := int64(buf.Len())
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objs)+1)
	buf.WriteString("0000000000 65535 f \n")
	for _, o := range objs {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[o.num])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n", len(objs)+1)
	if startxrefOverride > 0 {
		fmt.Fprintf(&buf, "%d\n", startxrefOverride)
	} else {
		fmt.Fprintf(&buf, "%d\n", xref)
	}
	buf.WriteString("%%EOF\n")
	return buf.Bytes()
}

// ap1EnsurePdftotext makes Extract take the pdftotext path. A real poppler
// binary is used when present; otherwise a stub emulating poppler's
// documented xref-repair behavior for this fixture is prepended to PATH.
func ap1EnsurePdftotext(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err == nil {
		t.Log("real pdftotext found on PATH; using it (poppler repairs the broken startxref)")
		return
	}
	dir := t.TempDir()
	stub := filepath.Join(dir, "pdftotext")
	script := `#!/bin/sh
# AP-1 test stub for poppler's pdftotext. The AP-1 fixture has a deliberately
# wrong startxref; poppler answers that damage class by reconstructing the
# xref (scanning the raw objects) and still extracting the text with exit
# status 0. This stub emulates exactly that: it ignores the xref and prints
# the literal string of every text-show operator in file order.
f=""
for a in "$@"; do
  case "$a" in
    -*) ;;
    *) if [ -f "$a" ]; then f="$a"; fi ;;
  esac
done
[ -n "$f" ] || exit 1
sed -n 's/.*(\(.*\)) Tj.*/\1/p' "$f"
`
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestBughuntAP1(t *testing.T) {
	page1 := []string{
		"Ayşe Örnek",
		"ayse@example.com",
		"Deneyim",
		"Yaz Stajyeri",
		"Go ile olçeklenen REST servisi yazdı ve PostgreSQL veritabanı kullandı.",
	}
	page2 := []string{
		"Beceriler",
		"Go ve PostgreSQL",
		"Docker ile paketlenen servisler ve gözlemlenebilirlik araçları.",
	}
	// "%PDF-1.4\n" is 9 bytes, so offset 9 is the first object, not the xref
	// table: a classic shifted-pointer damage that poppler repairs by
	// reconstructing the xref and that the strict go-pdf reader rejects.
	good := ap1BuildPDF(page1, page2, 0)
	broken := ap1BuildPDF(page1, page2, 9)

	// Setup proof 1: the fixture really is a two-page document — with an
	// intact startxref the page tree counts 2 pages, so the correct verdict
	// for the one-page check is FAIL.
	if n, err := pdftext.Pages(good); err != nil || n != 2 {
		t.Fatalf("test setup: intact fixture must count 2 pages, got n=%d err=%v", n, err)
	}
	// Setup proof 2: the trigger condition — Pages returns an error for the
	// broken-startxref variant.
	if n, err := pdftext.Pages(broken); err == nil {
		t.Fatalf("test setup: broken-startxref fixture must make Pages fail, got n=%d err=nil", n)
	}

	ap1EnsurePdftotext(t)

	cv := typst.CV{
		Name:    "Ayşe Örnek",
		Contact: []typst.Contact{{Text: "ayse@example.com"}},
		Sections: []typst.Section{
			{Heading: "Deneyim", Entries: []typst.Entry{{Title: "Yaz Stajyeri"}}},
			{Heading: "Beceriler", Entries: []typst.Entry{{Title: "Go ve PostgreSQL"}}},
		},
	}
	rep, err := CheckPDF(context.Background(), broken, cv, []string{"Go", "PostgreSQL"})
	if err != nil {
		// Fail closed by propagating the Pages error: correct behavior.
		return
	}
	// Fail closed inside the report is also correct: the page-count check
	// must not pass on an unreadable count.
	for _, c := range rep.Checks {
		if c.Name == i18n.L("apply.ats.pageCount") && c.OK {
			t.Errorf("page-count check passed with pages=%d although pdftext.Pages returned an error for this file: the discarded error lets an unreadable page count satisfy the one-page check", rep.Pages)
		}
	}
	if rep.OK {
		t.Errorf("overall ATS verdict is OK for a two-page PDF whose page count could not be read (pages=%d, method=%s)", rep.Pages, rep.Method)
	}
}
