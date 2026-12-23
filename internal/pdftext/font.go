package pdftext

import (
	"encoding/hex"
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
	f := &font{enc: pf.Encoder(), two: v.Key("Subtype").Name() == "Type0", em: 1}
	if f.two {
		f.cid = cidWidths(v)
		return f
	}
	if v.Key("Encoding").Kind() == pdf.Dict {
		f.codes = dictCodes(f.enc, v)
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
func toUnicode(cmap pdf.Value) map[int]string {
	if cmap.Kind() != pdf.Stream {
		return nil
	}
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
