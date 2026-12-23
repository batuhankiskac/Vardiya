package pdftext

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func r31bFlate(dict, s string) string {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	_, _ = z.Write([]byte(s))
	_ = z.Close()
	return r30bStream(dict+" /Filter /FlateDecode", b.String())
}

// LaTeX before 2025 writes no Encoding and no ToUnicode for its own fonts: the
// codes of "ffi", the dash, the bullet and "|" stand only in the font program.
func TestBughuntR31BFontProgramEncoding(t *testing.T) {
	font := func(names string) []string {
		return []string{
			"<< /Type /Font /Subtype /Type1 /BaseFont /ABCDEF+CMR10 /FirstChar 0 /LastChar 127 /Widths [" + strings.Repeat("500 ", 128) + "] /FontDescriptor 6 0 R >>",
			"<< /Type /FontDescriptor /FontName /ABCDEF+CMR10 /Flags 4 /FontFile 7 0 R >>",
			r31bFlate("/Length1 10", "%!PS-AdobeFont-1.0: CMR10\n/Encoding 256 array\n0 1 255 {1 index exch /.notdef put} for\n"+names+"readonly def\ncurrentfile eexec\ndup 79 /X put\n"),
		}
	}
	got := r30bRead(t, "BT /F1 10 Tf 72 720 Td [(O\\016ce)-333(2020)-333({)-333(2021)-333(j)-333(\\017)] TJ ET", "", "",
		font("dup 14 /ffi put\ndup 15 /bullet put\ndup 79 /O put\ndup 99 /c put\ndup 101 /e put\ndup 106 /bar put\ndup 123 /endash put\n")...)
	if want := "Oﬃce 2020 – 2021 | •"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	// A font program without names changes nothing.
	if got := r30bRead(t, "BT /F1 10 Tf 72 720 Td (Nurse) Tj ET", "", "", font("")...); got != "Nurse" {
		t.Errorf("text = %q", got)
	}
}

// LaTeX without T1 fonts draws "ş" as an accent and a letter over each other.
func TestBughuntR31BAccents(t *testing.T) {
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Sample /FirstChar 0 /LastChar 255 /Widths [" + strings.Repeat("500 ", 256) + "] " +
		"/Encoding << /Type /Encoding /Differences [16 /dotlessi 21 /breve 24 /cedilla 94 /circumflex 95 /dotaccent 127 /dieresis] >> >>"
	for in, want := range map[string]string{
		`[(C)500(\030)-131(a\025)500(gr\020)]TJ 29.6 2.5 Td [(\177)]TJ 0.3 -2.5 Td [(Ozg)-26(\177)500(un)-302(S)458(\030)-52(im)24(\030)383(sek)]TJ`: "Çağrı Özgün Şimşek",
		`[(_)500(Izmir)-333(k^)500(\020)]TJ`: "İzmir kî",
		`[(a)-333(\177)-333(b)]TJ`:           "a ¨ b",            // an accent that stands alone
		`[(Nurse)]TJ [(Nurse)2490(Nurse)]TJ`: "NurseNurse Nurse", // drawn twice for bold
	} {
		if got := r30bRead(t, "BT /F1 10 Tf 72 720 Td "+in+" ET", "", "", font); got != want {
			t.Errorf("%s: text = %q, want %q", in, got, want)
		}
	}
}

// Headings with letter spacing keep their words.
func TestBughuntR31BLetterSpacing(t *testing.T) {
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Sample /FirstChar 0 /LastChar 255 /Widths [" + strings.Repeat("500 ", 256) + "] >>"
	spaced := func(s string, gap int) string {
		return "[(" + strings.Join(strings.Split(s, ""), fmt.Sprintf(")-%d(", gap)) + ")]TJ"
	}
	for in, want := range map[string]string{
		spaced("WORK HISTORY", 240) + " 0 -20 Td (Nurse at a clinic) Tj": "WORK HISTORY\nNurse at a clinic",
		spaced("SKILLS", 280):                               "SKILLS",
		"[(Licence:)-250(A)-250(B)-250(C)]TJ":               "Licence: A B C",
		spaced("ABCDEF", 333):                               "A B C D E F", // words of one letter in LaTeX
		"[(A)-250(B)-250(C)-250(D)-700(1)-700(2)-700(3)]TJ": "A B C D 1 2 3",
	} {
		if got := r30bRead(t, "BT /F1 10 Tf 72 720 Td "+in+" ET", "", "", font); got != want {
			t.Errorf("%s: text = %q, want %q", in, got, want)
		}
	}
}

// A ToUnicode map can unpack to gigabytes.
func TestBughuntR31BLargeToUnicode(t *testing.T) {
	start := time.Now()
	got := r30bRead(t, "BT /F1 10 Tf (abab) Tj /F2 10 Tf 72 720 Td (Ayse) Tj ET", "<</Font<</F1 5 0 R/F2 7 0 R>>>>", "/Contents 4 0 R",
		"<< /Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 6 0 R /DescendantFonts [<</DW 500>>] >>",
		r31bFlate("", strings.Repeat("1 2 3 4 5 6 7 8 9 ", 1000000)),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	if got != "Ayse" || time.Since(start) > 2*time.Second {
		t.Errorf("text = %q after %v", got, time.Since(start))
	}
}

// A form that draws itself many times takes hours; a cancel must end that.
func TestBughuntR31BCancelInsidePage(t *testing.T) {
	data := string(r29cPDF("BT /F1 10 Tf 72 720 Td (Ayse) Tj ET /X Do", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		r30bStream("/Subtype /Form /Resources <</XObject <</X 6 0 R>>>>", strings.Repeat("/X Do ", 20))))
	old, page := "/MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >>", "/Resources <</Font<</F1 5 0 R>>/XObject<</X 6 0 R>>>>"
	data = strings.Replace(data, old, page+strings.Repeat(" ", len(old)-len(page)), 1)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := viaGoContext(ctx, []byte(data))
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Errorf("err = %v after %v", err, time.Since(start))
	}
}

// A map or font program that the reader cannot unpack does not cost the text.
func TestBughuntR31BUnknownFilters(t *testing.T) {
	lzw := r30bStream("/Filter /LZWDecode", "xyz")
	for _, dict := range []string{
		"/ToUnicode 6 0 R /Encoding << /Type /Encoding /Differences [39 /quoteright] >>",
		"/ToUnicode 6 0 R /Encoding /WinAnsiEncoding",
		"/ToUnicode 6 0 R",
		"/FontDescriptor << /FontFile 6 0 R >>",
	} {
		if got := r30bRead(t, "BT /F1 10 Tf 72 720 Td (Nurse) Tj ET", "", "", "<< /Type /Font /Subtype /Type1 /BaseFont /Sample "+dict+" >>", lzw); got != "Nurse" {
			t.Errorf("%s: text = %q", dict, got)
		}
	}
	// The encoding is known; the large map is not needed.
	if got := r30bRead(t, "BT /F1 10 Tf 72 720 Td (Nurse) Tj ET", "", "", "<< /Type /Font /Subtype /Type1 /BaseFont /Sample /ToUnicode 6 0 R /Encoding /WinAnsiEncoding >>",
		r31bFlate("", strings.Repeat("1 2 3 4 5 6 7 8 9 ", 1000000))); got != "Nurse" {
		t.Errorf("text = %q", got)
	}
}
