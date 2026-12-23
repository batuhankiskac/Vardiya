package pdftext

import (
	"fmt"
	"strings"
	"testing"
)

const r30bPage = "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>"

func r30bStream(dict, s string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(s), s)
}

func r30bRead(t *testing.T, content, resources, contents string, objs ...string) string {
	t.Helper()
	data := string(r29cPDF(content, objs...))
	if resources != "" {
		// Same length, so that the offsets stay right.
		page := strings.Replace(r30bPage, "<< /Font << /F1 5 0 R >> >>", resources, 1)
		page = strings.Replace(page, "/Contents 4 0 R", contents, 1)
		grow := len(page) - len(r30bPage)
		data = strings.Replace(data, "/MediaBox [0 0 612 792]", "", 1)
		pad := len("/MediaBox [0 0 612 792]") - grow
		if pad < 0 {
			t.Fatalf("page dictionary %d bytes too long", -pad)
		}
		page = strings.Replace(page, "/MediaBox [0 0 612 792]", "", 1) + strings.Repeat(" ", pad)
		data = strings.Replace(data, strings.Replace(r30bPage, "/MediaBox [0 0 612 792]", "", 1), page, 1)
	}
	text, err := viaGo([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(text)
}

func r30bCmap(hexDigits int, text string) (cmap string, hex func(string) string) {
	codes := map[rune]int{}
	var m strings.Builder
	for _, r := range text {
		if codes[r] == 0 {
			codes[r] = len(codes) + 1
			fmt.Fprintf(&m, "<%0*X> <%04X>\n", hexDigits, codes[r], r)
		}
	}
	cmap = fmt.Sprintf("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n1 begincodespacerange\n<%0*X> <%s>\nendcodespacerange\n%d beginbfchar\n%sendbfchar\nendcmap\nend\nend",
		hexDigits, 0, strings.Repeat("F", hexDigits), len(codes), m.String())
	return cmap, func(s string) string {
		var b strings.Builder
		for _, r := range s {
			fmt.Fprintf(&b, "%0*X", hexDigits, codes[r])
		}
		return "<" + b.String() + ">"
	}
}

// Chrome writes web fonts with weights (Google Fonts) and OpenType fonts as Type 3
// fonts: the glyph names say nothing, only the ToUnicode map does.
func TestBughuntR30BType3Font(t *testing.T) {
	cmap, hex := r30bCmap(2, "Ayşe Güneş B2")
	font := []string{
		"<< /Type /Font /Subtype /Type3 /FontMatrix [0.0005 0 0 0.0005 0 0] /FontBBox [0 -400 1200 1500] /FirstChar 0 /LastChar 20 /Widths [" + strings.Repeat("1000 ", 21) + "] " +
			"/CharProcs << >> /Encoding << /Type /Encoding /Differences [0 /g0 /g1 /g2 /g3 /g4 /g5 /g6 /g7 /g8 /g9 /gA /gB] >> /ToUnicode 6 0 R >>",
		r30bStream("", cmap),
	}
	// 6 points per letter at size 12.
	got := r30bRead(t, "BT /F1 12 Tf 1 0 0 1 72 720 Tm "+hex("Ay")+" Tj 12 0 Td "+hex("şe Güneş")+" Tj 1 0 0 1 300 720 Tm "+hex("B2")+" Tj ET", "", "", font...)
	if want := "Ayşe Güneş B2"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

// LaTeX has no space glyphs: words are moved apart inside one TJ array.
func TestBughuntR30BLatexSpaces(t *testing.T) {
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /ABCDEF+LMRoman10-Regular /FirstChar 0 /LastChar 255 /Widths [" + strings.Repeat("500 ", 256) + "] " +
		"/Encoding << /Type /Encoding /Differences [25 /dotlessi 28 /fi 158 /g41 179 /scedilla] >> >>"
	got := r30bRead(t, "BT /F1 10 Tf 72 720 Td [(A)28(yl\\031k)-333(kapan\\031\\263)-278(o\\034ce,)-333(.NET)] TJ 0 -14 Td [(T)83(eam)] TJ ET", "", "", font)
	if want := "Aylık kapanış oﬁce, .NET\nTeam"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

// Word and cairo put the letters outside of Windows-1252 into a second, two-byte font.
func TestBughuntR30BMixedFonts(t *testing.T) {
	cmap, hex := r30bCmap(4, "şığİ")
	objs := []string{
		"<< /Type /Font /Subtype /TrueType /BaseFont /AAAAAA+Calibri /Encoding /WinAnsiEncoding /FirstChar 32 /LastChar 255 /Widths [" + strings.Repeat("500 ", 224) + "] >>",
		r30bStream("", cmap),
		"<< /Type /Font /Subtype /Type0 /BaseFont /BBBBBB+Calibri /Encoding /Identity-H /ToUnicode 6 0 R /DescendantFonts [<</DW 500>>] >>",
	}
	res := "<< /Font << /F1 5 0 R /F2 7 0 R >> >>"
	for name, content := range map[string]string{
		"pen goes on":       "BT /F1 10 Tf 72 720 Td (Ay) Tj /F2 10 Tf " + hex("ş") + " Tj /F1 10 Tf (e Y) Tj /F2 10 Tf " + hex("ı") + " Tj /F1 10 Tf (ld) Tj ET",
		"placed one by one": "BT /F1 10 Tf 1 0 0 1 72 720 Tm [(Ay)] TJ ET BT /F2 10 Tf 1 0 0 1 82 720 Tm [" + hex("ş") + "] TJ ET BT /F1 10 Tf 1 0 0 1 87 720 Tm [(e Y)] TJ ET BT /F2 10 Tf 1 0 0 1 102 720 Tm [" + hex("ı") + "] TJ ET BT /F1 10 Tf 1 0 0 1 107 720 Tm [(ld)] TJ ET",
	} {
		if got, want := r30bRead(t, content, res, "/Contents 4 0 R", objs...), "Ayşe Yıld"; got != want {
			t.Errorf("%s: text = %q, want %q", name, got, want)
		}
	}
}

// Text with opacity (Chrome) and whole pages of some makers stand in form XObjects.
func TestBughuntR30BForms(t *testing.T) {
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
	form := r30bStream("/Type /XObject /Subtype /Form /BBox [0 0 600 800] /Matrix [1 0 0 1 0 -20] /Resources << /Font << /F1 5 0 R >> /XObject << /X 6 0 R >> >>",
		"BT /F1 10 Tf 72 720 Td (Nurse) Tj ET /X Do")
	got := r30bRead(t, "BT /F1 10 Tf 72 720 Td (Ayse) Tj ET q /X Do Q BT /F1 10 Tf 72 600 Td (End) Tj ET",
		"<</Font<</F1 5 0 R>>/XObject<</X 6 0 R>>>>", "/Contents 4 0 R", font, form)
	// The form draws itself: that must end.
	if !strings.HasPrefix(got, "Ayse\nNurse\n") || !strings.HasSuffix(got, "\nEnd") {
		t.Errorf("text = %q", got)
	}
}

// A large or damaged drawing in a form does not cost the text of the page.
func TestBughuntR30BUnreadableForms(t *testing.T) {
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
	for _, ops := range []string{strings.Repeat("1 2 m 3 4 l S\n", 400000), "BT (a) (b) Tj ET", "Q Q EMC EMC q /Span <</ActualText (x)>> BDC"} {
		got := r30bRead(t, "q /X Do Q BT /F1 10 Tf 72 720 Td (Ayse) Tj ET", "<</Font<</F1 5 0 R>>/XObject<</X 6 0 R>>>>", "/Contents 4 0 R", font,
			r30bStream("/Type /XObject /Subtype /Form /BBox [0 0 600 800]", ops))
		if got != "Ayse" {
			t.Errorf("%.20q: text = %q", ops, got)
		}
	}
}

func TestBughuntR30BSeveralStreams(t *testing.T) {
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
	got := r30bRead(t, "BT /F1 10 Tf 1 0 0 1 72 720 Tm (Ayse) Tj 0 -14 Td (Nurse) Tj ET", "<</Font<</F1 5 0 R>>>>", "/Contents[4 0 R 6 0 R]", font,
		r30bStream("", "BT /F1 10 Tf 72 706 Td (, Ankara) Tj (, TR) Tj ET"))
	if want := "Ayse\nNurse, Ankara, TR"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestBughuntR30BActualText(t *testing.T) {
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Sample /FirstChar 0 /LastChar 255 /Widths [" + strings.Repeat("500 ", 256) + "] >>"
	got := r30bRead(t, "BT /F1 10 Tf 72 720 Td (Tel ) Tj /Span <</ActualText (+)>> BDC () Tj (x) Tj (y) Tj EMC (90) Tj /P <</MCID 0>> BDC ( TR) Tj EMC ET", "", "", font)
	if want := "Tel +90 TR"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}
