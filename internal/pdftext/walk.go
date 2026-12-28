package pdftext

import (
	"context"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	"golang.org/x/text/unicode/norm"
)

// The reader's own Page.Content does not serve for CVs: it drops the spaces of
// LaTeX files (gaps inside a TJ array), knows no widths of two-byte fonts, reads
// no form XObjects, ignores the ToUnicode map of fonts that also have an
// Encoding dictionary (Chrome's Type 3 fonts), and adds a glyph after every
// array. This walker keeps the pen position itself and writes the text directly.

// maxFormDepth bounds forms drawn inside forms.
const maxFormDepth = 12

type matrix [6]float64 // a b c d e f, as in the file

func (x matrix) mul(y matrix) matrix {
	return matrix{
		x[0]*y[0] + x[1]*y[2], x[0]*y[1] + x[1]*y[3],
		x[2]*y[0] + x[3]*y[2], x[2]*y[1] + x[3]*y[3],
		x[4]*y[0] + x[5]*y[2] + y[4], x[4]*y[1] + x[5]*y[3] + y[5],
	}
}

type gstate struct {
	font                              *font
	size, charSp, wordSp, scale, lead float64
	rise                              float64
	ctm                               matrix
}

type walker struct {
	ctx   context.Context
	out   []byte
	forms *int64 // see contentFits
	fonts map[string]*font

	g      gstate
	tm, lm matrix

	spans  []*string // open marked content; its ActualText, nil when it has none
	actual *string   // the text that stands for the strings of an open span

	started bool
	last    rune    // the last rune written
	x, y    float64 // where the last string ended
	unknown bool    // the font of the last string has no widths, so x, y is short
	array   bool    // the last string was in a TJ array
	moved   bool    // the text position was set anew since then
	even    spread
}

// spread is a run of single letters with even gaps: a heading with letter spacing.
type spread struct {
	gap    float64 // the first gap, in em
	spaces []int   // offsets in out of the spaces written for the gaps
	single bool    // the last string was one letter
}

// pageText appends the text of a page in drawing order. forms bounds
// what the forms of the document may unpack to. It panics when ctx ends.
func pageText(ctx context.Context, sb *strings.Builder, page pdf.Value, forms *int64) {
	ident := matrix{1, 0, 0, 1, 0, 0}
	w := &walker{ctx: ctx, forms: forms, fonts: map[string]*font{}, tm: ident, lm: ident}
	w.g = gstate{scale: 1, ctm: ident}
	if !page.Key("Contents").IsNull() {
		w.run(page.Key("Contents"), pdf.Page{V: page}.Resources(), "", 0)
	}
	w.fields(page)
	w.closeRun()
	sb.Write(norm.NFC.Bytes(w.out))
}

// fields appends what was typed into the fields of a form, and notes written on the page:
// the page content has only the empty form.
func (w *walker) fields(page pdf.Value) {
	defer func() { _ = recover() }() // nor does a damaged list of them
	annots := page.Key("Annots")
	for i := range annots.Len() {
		if w.ctx.Err() != nil || *w.forms <= 0 {
			return
		}
		func() {
			defer func() { _ = recover() }() // a damaged field does not cost the page
			w.field(annots.Index(i), "/annot"+strconv.Itoa(i))
		}()
	}
}

func (w *walker) field(a pdf.Value, path string) {
	inherited := func(key string) pdf.Value { // a field with several widgets has them as its kids
		v := a
		for range maxFormDepth {
			if x := v.Key(key); !x.IsNull() {
				return x
			}
			v = v.Key("Parent")
		}
		return pdf.Value{}
	}
	const invisible, hidden, noView, password = 1, 1 << 1, 1 << 5, 1 << 13
	if a.Key("F").Int64()&(invisible|hidden|noView) != 0 {
		return
	}
	value, choice := a.Key("Contents"), false
	switch a.Key("Subtype").Name() {
	case "FreeText":
	case "Widget":
		if ft := inherited("FT").Name(); ft != "Tx" && ft != "Ch" || ft == "Tx" && inherited("Ff").Int64()&password != 0 {
			return
		}
		value, choice = inherited("V"), inherited("FT").Name() == "Ch"
	default:
		return
	}
	ident := matrix{1, 0, 0, 1, 0, 0}
	w.g = gstate{scale: 1, ctm: ident}
	w.tm, w.lm, w.spans, w.actual, w.moved = ident, ident, nil, nil, true
	if rect := a.Key("Rect"); rect.Len() == 4 {
		w.g.ctm[4], w.g.ctm[5] = min(rect.Index(0).Float64(), rect.Index(2).Float64()), min(rect.Index(1).Float64(), rect.Index(3).Float64())
	}
	// The value is exact, the drawing may have a font that cannot be read back. Of a choice
	// the value may be a code, and what it says stands in the drawing only.
	typed := func() bool {
		s := strings.TrimSpace(value.Text())
		if s == "" || int64(len(s)) > *w.forms {
			return false
		}
		*w.forms -= int64(len(s))
		w.closeRun()
		w.out = append(append(append(w.out, '\n'), strings.ReplaceAll(s, "\r", "\n")...), '\n')
		w.started, w.last = false, '\n'
		return true
	}
	if !choice && typed() {
		return
	}
	before := len(w.out)
	if look := a.Key("AP").Key("N"); look.Kind() == pdf.Stream && contentFits(look, w.forms) {
		func() {
			defer func() { _ = recover() }()
			w.run(look, look.Key("Resources"), path, 1)
		}()
	}
	if choice && strings.TrimSpace(string(w.out[before:])) == "" {
		typed()
	}
}

func (w *walker) run(content, res pdf.Value, path string, depth int) {
	var saved []gstate
	do := func(stk *pdf.Stack, op string) {
		if err := w.ctx.Err(); err != nil {
			panic(err)
		}
		args := make([]pdf.Value, stk.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		g := &w.g
		// nums returns the last n operands, nil when there are fewer.
		nums := func(n int) []float64 {
			if len(args) < n {
				return nil
			}
			out := make([]float64, n)
			for i, a := range args[len(args)-n:] {
				out[i] = a.Float64()
			}
			return out
		}
		set := func(p *float64) {
			if v := nums(1); v != nil {
				*p = v[0]
			}
		}
		switch op {
		case "q":
			saved = append(saved, *g)
		case "Q":
			if n := len(saved); n > 0 {
				*g, saved = saved[n-1], saved[:n-1]
			}
		case "cm":
			if v := nums(6); v != nil {
				g.ctm = matrix(v).mul(g.ctm)
			}
		case "Tc":
			set(&g.charSp)
		case "Tw":
			set(&g.wordSp)
		case "TL":
			set(&g.lead)
		case "Ts":
			set(&g.rise)
		case "Tz":
			if v := nums(1); v != nil {
				g.scale = v[0] / 100
			}
		case "Tf":
			if len(args) < 2 {
				return
			}
			g.size = args[len(args)-1].Float64()
			name := args[len(args)-2].Name()
			key := path + "/" + name
			if w.fonts[key] == nil {
				w.fonts[key] = newFont(res.Key("Font").Key(name))
			}
			g.font = w.fonts[key]
		case "BT":
			w.place(matrix{1, 0, 0, 1, 0, 0})
		case "Tm":
			if v := nums(6); v != nil {
				w.place(matrix(v))
			}
		case "Td", "TD":
			if v := nums(2); v != nil {
				if op == "TD" {
					g.lead = -v[1]
				}
				w.nextLine(v[0], v[1])
			}
		case "T*":
			w.nextLine(0, -g.lead)
		case "'", "\"", "Tj":
			want := 1
			if op == "\"" {
				want = 3
			}
			if len(args) != want {
				panic("bad " + op + " operator")
			}
			if want == 3 {
				g.wordSp, g.charSp = args[0].Float64(), args[1].Float64()
			}
			if op != "Tj" {
				w.nextLine(0, -g.lead)
			}
			w.show(args[want-1].RawString(), false)
		case "TJ":
			if len(args) == 0 {
				return
			}
			v := args[len(args)-1]
			for i := 0; i < v.Len(); i++ {
				if x := v.Index(i); x.Kind() == pdf.String {
					w.show(x.RawString(), true)
				} else {
					w.advance(-x.Float64() / 1000 * g.size * g.scale)
				}
			}
		case "BMC", "BDC":
			var span *string
			if n := len(args); op == "BDC" && n > 0 && w.actual == nil {
				p := args[n-1]
				if p.Kind() == pdf.Name {
					p = res.Key("Properties").Key(p.Name())
				}
				if a := p.Key("ActualText"); a.Kind() == pdf.String {
					s := a.Text()
					span = &s
					w.actual = span
				}
			}
			w.spans = append(w.spans, span)
		case "EMC":
			if n := len(w.spans); n > 0 {
				if w.spans[n-1] != nil {
					w.actual = nil
				}
				w.spans = w.spans[:n-1]
			}
		case "Do":
			if len(args) == 0 {
				return
			}
			name := args[len(args)-1].Name()
			form := res.Key("XObject").Key(name)
			if form.Key("Subtype").Name() != "Form" || depth >= maxFormDepth {
				return
			}
			if !contentFits(form, w.forms) {
				return // a large drawing; the text of the page stands
			}
			outer, tm, lm, spans, actual := *g, w.tm, w.lm, w.spans, w.actual
			if m := form.Key("Matrix"); m.Len() == 6 {
				var fm matrix
				for i := range fm {
					fm[i] = m.Index(i).Float64()
				}
				g.ctm = fm.mul(g.ctm)
			}
			inner, innerPath := form.Key("Resources"), path+"/"+name
			if inner.IsNull() {
				inner, innerPath = res, path
			}
			func() {
				defer func() { _ = recover() }() // a damaged form does not cost the page
				w.run(form, inner, innerPath, depth+1)
			}()
			w.g, w.tm, w.lm, w.spans, w.actual, w.moved = outer, tm, lm, spans, actual, true
		}
	}
	for _, c := range parts(content) {
		pdf.Interpret(c, do)
	}
}

// parts returns the streams to interpret one by one. The reader joins an array of
// streams without a space, so that "ET" and "BT" would become one word "ETBT".
func parts(content pdf.Value) []pdf.Value {
	var out []pdf.Value
	clean := true
	for i := 0; i < content.Len() && content.Kind() == pdf.Array; i++ {
		out = append(out, content.Index(i))
		rc := out[i].Reader()
		b, _ := io.ReadAll(rc)
		rc.Close()
		clean = clean && (len(b) == 0 || strings.IndexByte("\n\r\t ", b[len(b)-1]) >= 0)
	}
	if clean {
		return []pdf.Value{content}
	}
	return out
}

func (w *walker) place(m matrix) {
	w.tm, w.lm, w.moved = m, m, true
}

func (w *walker) nextLine(tx, ty float64) {
	w.place(matrix{1, 0, 0, 1, tx, ty}.mul(w.lm))
}

func (w *walker) advance(tx float64) {
	w.tm = matrix{1, 0, 0, 1, tx, 0}.mul(w.tm)
}

// show writes one string, after a new line when the baseline has moved and a
// space when there is a gap: many files position every word themselves and
// contain no space glyphs.
func (w *walker) show(raw string, array bool) {
	if raw == "" {
		return
	}
	g := &w.g
	f := g.font
	if f == nil {
		f = newFont(pdf.Value{})
		g.font = f
	}
	text := f.decode(raw)
	if w.actual != nil { // for the first string of the span; the others add nothing
		text, *w.actual = *w.actual, ""
	}
	trm := matrix{g.size * g.scale, 0, 0, g.size, 0, g.rise}.mul(w.tm).mul(g.ctm)
	em := math.Hypot(trm[0], trm[1])
	width, known := f.width(raw)
	w.advance((width*g.size + g.charSp*float64(f.glyphs(raw)) + g.wordSp*float64(f.spaces(raw))) * g.scale)
	end := matrix{1, 0, 0, 1, 0, g.rise}.mul(w.tm).mul(g.ctm)
	if text == "" {
		if w.actual != nil {
			w.x, w.y = end[4], end[5]
		}
		return
	}
	single := utf8.RuneCountInString(text) == 1
	if w.started && em > 0 {
		dx, dy := trm[4]-w.x, trm[5]-w.y
		ux, uy := trm[0]/em, trm[1]/em
		em *= f.em
		along, off := dx*ux+dy*uy, math.Abs(dy*ux-dx*uy)
		gap := math.Abs(along)
		first, size := utf8.DecodeRuneInString(text)
		line := off > max(em*0.4, 1)
		if !line && single && w.even.single && !w.unknown && along > 0 && along < em*0.3 && !unicode.IsSpace(first) && !unicode.IsSpace(w.last) {
			if len(w.even.spaces) == 0 {
				w.even.gap = along / em
			} else if math.Abs(along/em-w.even.gap) > 0.1 {
				w.closeRun()
				w.even.gap = along / em
			}
			if gap > em*0.2 {
				w.even.spaces = append(w.even.spaces, len(w.out))
			}
		} else if line || !single || !unicode.IsSpace(first) && !unicode.IsSpace(w.last) {
			w.closeRun()
		}
		switch {
		case line:
			w.out = append(w.out, '\n')
		case along < -em*0.2 && !w.unknown && single && accents[first] != 0 && unicode.IsLetter(w.last):
			text = string(accents[first]) // drawn over the letter before it
		case along < -em*0.2 && !w.unknown && accents[w.last] != 0 && unicode.IsLetter(first):
			// TeX draws the accent, then the letter under it.
			mark := accents[w.last]
			w.out = w.out[:len(w.out)-utf8.RuneLen(w.last)]
			if first == 'ı' && mark != '\u0327' {
				first = 'i'
			}
			text = string(first) + string(mark) + text[size:]
		case gap <= em*0.2 || unicode.IsSpace(first) || unicode.IsSpace(w.last):
		case w.unknown && w.moved && !w.array:
			// No width and one string per line part: the end is not known.
		case w.unknown && w.moved && strings.ContainsRune(",.;:!?)", first) && !startsWord(text[utf8.RuneLen(first):]):
			// Without widths x is where the array began: a comma there follows
			// the word directly, but ".NET" is a word.
		default:
			w.out = append(w.out, ' ')
		}
	}
	w.out = append(w.out, text...)
	w.last, _ = utf8.DecodeLastRuneInString(text)
	w.x, w.y = end[4], end[5]
	w.started, w.unknown, w.array, w.moved = true, !known, array, false
	w.even.single = single
}

// accents are the spacing accents and what combines with the letter below.
var accents = map[rune]rune{
	'`': '\u0300', '´': '\u0301', 'ˆ': '\u0302', '˜': '\u0303', '¯': '\u0304', '˘': '\u0306', '˙': '\u0307',
	'¨': '\u0308', '˚': '\u030A', '˝': '\u030B', 'ˇ': '\u030C', '¸': '\u0327', '˛': '\u0328',
}

// closeRun ends a run of single letters. When it was long enough to be a heading
// with letter spacing, the spaces between its letters go.
func (w *walker) closeRun() {
	if at := w.even.spaces; len(at) >= 4 {
		end := at[0]
		for i, p := range at {
			next := len(w.out)
			if i+1 < len(at) {
				next = at[i+1]
			}
			end += copy(w.out[end:], w.out[p+1:next])
		}
		w.out = w.out[:end]
	}
	w.even.spaces = w.even.spaces[:0]
}
