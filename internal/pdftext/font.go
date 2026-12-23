package pdftext

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	"golang.org/x/text/encoding/charmap"
)

// A font decodes and measures the strings shown in it.
type font struct {
	enc   pdf.TextEncoding
	codes *[256]string         // simple fonts with an Encoding dictionary; replaces enc
	cid   func(string) float64 // width in em of a string in a two-byte font, nil when not known
	two   bool                 // composite font
	em    float64              // height of the letters at size 1; not 1 in some Type 3 fonts

	first  int
	widths []float64 // in em, simple fonts
}

func newFont(v pdf.Value) *font {
	pf := pdf.Font{V: v}
	f := &font{two: v.Key("Subtype").Name() == "Type0", em: 1}
	if name := v.Key("Encoding"); (name.IsNull() || name.Name() == "Identity-H") && hugeMap(v.Key("ToUnicode")) {
		f.codes = new([256]string) // no text
	} else {
		f.enc = pf.Encoder()
	}
	if f.two {
		f.cid = cidWidths(v)
		return f
	}
	if f.codes == nil && v.Key("Encoding").Kind() == pdf.Dict {
		f.codes = dictCodes(f.enc, v)
	} else if own := ownEncoding(v); !own.IsNull() {
		f.codes = dictCodes((&pdf.Font{V: own}).Encoder(), own)
	}
	unit := 0.001
	if m := v.Key("FontMatrix"); v.Key("Subtype").Name() == "Type3" && m.Len() == 6 {
		unit = math.Abs(m.Index(0).Float64())
		if box := v.Key("FontBBox"); box.Len() == 4 {
			f.em = max(1, math.Abs((box.Index(3).Float64()-box.Index(1).Float64())*m.Index(3).Float64()))
		}
	}
	f.first = pf.FirstChar()
	for _, w := range pf.Widths() {
		f.widths = append(f.widths, w*unit)
	}
	return f
}

// hugeMap reports a ToUnicode map that would take gigabytes to read.
func hugeMap(cmap pdf.Value) bool {
	defer func() { _ = recover() }() // an unknown filter: the encoder copes with it
	limit := int64(maxPageContent)
	return !contentFits(cmap, &limit)
}

func (f *font) decode(raw string) string {
	if f.codes != nil {
		var b strings.Builder
		for i := 0; i < len(raw); i++ {
			b.WriteString(f.codes[raw[i]])
		}
		return b.String()
	}
	s := f.enc.Decode(raw)
	if f.two {
		// Icons have no text. In simple fonts U+FFFD stays, so that the check of
		// our own CV in apply/ats.go sees it.
		s = strings.ReplaceAll(s, "\uFFFD", "")
	}
	return s
}

// width returns the width of a string in em; known is false when the font does
// not say it.
func (f *font) width(raw string) (sum float64, known bool) {
	if f.two {
		if f.cid == nil {
			return 0, false
		}
		return f.cid(raw), true
	}
	for i := 0; i < len(raw); i++ {
		if k := int(raw[i]) - f.first; k >= 0 && k < len(f.widths) {
			sum += f.widths[k]
		}
	}
	return sum, sum > 0
}

// glyphs and spaces count what character and word spacing apply to.
func (f *font) glyphs(raw string) int {
	if f.two {
		return len(raw) / 2
	}
	return len(raw)
}

func (f *font) spaces(raw string) int {
	if f.two {
		return 0
	}
	return strings.Count(raw, " ")
}

// dictCodes is the text of each code of a simple font with an Encoding
// dictionary: from its ToUnicode map, else from the glyph names, which enc knows.
func dictCodes(enc pdf.TextEncoding, v pdf.Value) *[256]string {
	uni := toUnicode(v.Key("ToUnicode"))
	names := glyphNames(v.Key("Encoding").Key("Differences"))
	base := charmap.Windows1252
	if v.Key("Encoding").Key("BaseEncoding").Name() == "MacRomanEncoding" {
		base = charmap.Macintosh
	}
	var out [256]string
	for i := range out {
		if s := uni[i]; s != "" {
			out[i] = s
			continue
		}
		s := enc.Decode(string([]byte{byte(i)}))
		switch name := names[i]; {
		case s != string(rune(i)): // a glyph name it knows
		case name == "" && i >= 0x80:
			s = string(base.DecodeByte(byte(i)))
		case uni != nil && strings.ContainsAny(name, "0123456789"):
			s = "" // "g41": the code says nothing, and the map leaves it out
		}
		out[i] = s
	}
	return &out
}

func glyphNames(diff pdf.Value) map[int]string {
	out := map[int]string{}
	code := 0
	for i := 0; i < diff.Len(); i++ {
		switch x := diff.Index(i); x.Kind() {
		case pdf.Integer:
			code = int(x.Int64())
		case pdf.Name:
			out[code] = x.Name()
			code++
		}
	}
	return out
}

var (
	reBF    = regexp.MustCompile(`(?s)beginbf(char|range)(.*?)endbf`)
	reToken = regexp.MustCompile(`<[^<>]*>|\[|\]`)
)

// toUnicode reads the ToUnicode map of a simple font, nil when there is none.
func toUnicode(cmap pdf.Value) (codes map[int]string) {
	if cmap.Kind() != pdf.Stream {
		return nil
	}
	defer func() {
		if recover() != nil { // an unknown filter; the glyph names remain
			codes = nil
		}
	}()
	rc := cmap.Reader()
	defer rc.Close()
	data, _ := io.ReadAll(io.LimitReader(rc, 1<<20))
	out := map[int]string{}
	hexBytes := func(tok string) []byte {
		tok = strings.Join(strings.Fields(strings.Trim(tok, "<>")), "")
		b, _ := hex.DecodeString(tok)
		return b
	}
	code := func(tok string) int {
		n := 0
		for _, b := range hexBytes(tok) {
			n = min(n<<8|int(b), 1<<16)
		}
		return n
	}
	put := func(c int, tok string, add int) {
		var u []uint16
		dst := hexBytes(tok)
		for i := 0; i+1 < len(dst); i += 2 {
			u = append(u, uint16(dst[i])<<8|uint16(dst[i+1]))
		}
		if len(u) == 0 {
			return
		}
		u[len(u)-1] += uint16(add)
		if s := string(utf16.Decode(u)); s != "\x00" && s != string(utf8.RuneError) {
			out[c] = s
		}
	}
	for _, m := range reBF.FindAllSubmatch(data, -1) {
		toks := reToken.FindAllString(string(m[2]), -1)
		if string(m[1]) == "char" {
			for ; len(toks) >= 2; toks = toks[2:] {
				put(code(toks[0]), toks[1], 0)
			}
			continue
		}
		for len(toks) >= 3 {
			lo, hi := code(toks[0]), min(code(toks[1]), 255)
			if toks[2] != "[" {
				for c := lo; c <= hi; c++ {
					put(c, toks[2], c-lo)
				}
				toks = toks[3:]
				continue
			}
			toks = toks[3:]
			for c := lo; len(toks) > 0 && toks[0] != "]"; c++ {
				put(c, toks[0], 0)
				toks = toks[1:]
			}
			toks = toks[min(1, len(toks)):]
		}
	}
	return out
}

// cidWidths returns the function that measures a string of a two-byte
// Identity-H font in em; nil for other fonts.
func cidWidths(font pdf.Value) func(string) float64 {
	desc := font.Key("DescendantFonts").Index(0)
	if font.Key("Encoding").Name() != "Identity-H" || desc.Kind() != pdf.Dict {
		return nil
	}
	dw := 1000.0
	if v := desc.Key("DW"); !v.IsNull() {
		dw = v.Float64()
	}
	ws := map[int]float64{}
	w := desc.Key("W") // "first [w w ...]" or "first last w"
	left := 1 << 17    // a damaged file can repeat the full range
	for i := 0; i+1 < w.Len() && left > 0; {
		first, next := int(w.Index(i).Int64()), w.Index(i+1)
		if next.Kind() == pdf.Array {
			for k := 0; k < next.Len(); k++ {
				ws[first+k] = next.Index(k).Float64()
			}
			i += 2
			continue
		}
		for c := first; c <= int(next.Int64()) && c <= 0xFFFF && left > 0; c++ {
			left--
			ws[c] = w.Index(i + 2).Float64()
		}
		i += 3
	}
	return func(s string) float64 {
		sum := 0.0
		for i := 0; i+1 < len(s); i += 2 {
			if v, ok := ws[int(s[i])<<8|int(s[i+1])]; ok {
				sum += v
			} else {
				sum += dw
			}
		}
		return sum / 1000
	}
}

var reDup = regexp.MustCompile(`dup\s+(\d{1,3})\s*/([A-Za-z0-9._]+)\s+put\b`)

// ownEncoding returns a font dictionary with the encoding that stands in the font
// program of a Type 1 font, null when the file says how to read the font.
// LaTeX leaves it at that: "fi", the dash and the bullet have codes of their own.
func ownEncoding(v pdf.Value) pdf.Value {
	defer func() { _ = recover() }() // an unknown filter: as if it said nothing
	file := v.Key("FontDescriptor").Key("FontFile")
	if v.Key("Subtype").Name() != "Type1" || !v.Key("Encoding").IsNull() || !v.Key("ToUnicode").IsNull() || file.Kind() != pdf.Stream {
		return pdf.Value{}
	}
	rc := file.Reader()
	defer rc.Close()
	head, _ := io.ReadAll(io.LimitReader(rc, 1<<16))
	if i := bytes.Index(head, []byte("eexec")); i >= 0 {
		head = head[:i]
	}
	var diff strings.Builder
	for _, m := range reDup.FindAllSubmatch(head, -1) {
		fmt.Fprintf(&diff, " %s /%s", m[1], m[2])
	}
	if diff.Len() == 0 {
		return pdf.Value{}
	}
	// The reader knows the glyph names but only takes them from a file.
	doc := "%PDF-1.4\nxref\n0 0\ntrailer\n<< /Size 1 /Font << /Encoding << /Differences [" + diff.String() + " ] >> >> >>\nstartxref\n9\n%%EOF\n"
	r, err := pdf.NewReader(strings.NewReader(doc), int64(len(doc)))
	if err != nil {
		return pdf.Value{}
	}
	return r.Trailer().Key("Font")
}
