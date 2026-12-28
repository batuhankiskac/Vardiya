package apply

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// ATSCheck is one line of the readability report.
type ATSCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// ATSReport is the result of re-reading the rendered PDF like a parser would.
type ATSReport struct {
	Method string     `json:"method"` // pdftotext | go-pdf
	Pages  int        `json:"pages"`
	Text   string     `json:"text"`
	Checks []ATSCheck `json:"checks"`
	OK     bool       `json:"ok"`
}

// squash folds text and removes whitespace, so line breaks and spacing
// differences of the extractor do not matter when looking for a string.
func squash(s string) string {
	var sb strings.Builder
	for _, r := range textnorm.Fold(s) {
		if !unicode.IsSpace(r) && !unicode.Is(unicode.Bidi_Control, r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// findIn returns where want stands in the squashed text sq, and its length there; -1 when
// it does not. Extractors give right-to-left text word by word or letter by letter the
// wrong way round, though the page is right.
func findIn(sq, want string) (at, n int) {
	w := squash(want)
	if i := strings.Index(sq, w); i >= 0 || !strings.ContainsFunc(want, rightToLeft) {
		return i, len(w)
	}
	words := strings.Fields(want)
	slices.Reverse(words)
	letters := []rune(w)
	slices.Reverse(letters)
	for _, v := range []string{squash(strings.Join(words, "")), string(letters)} {
		if i := strings.Index(sq, v); i >= 0 {
			return i, len(v)
		}
	}
	return -1, len(w)
}

func rightToLeft(r rune) bool {
	return unicode.In(r, unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko)
}

func hasText(sq, want string) bool {
	i, _ := findIn(sq, want)
	return i >= 0
}

// CheckPDF extracts the text of the rendered CV and verifies what an ATS
// needs: the name and e-mail are readable, the section headings are present
// in the template's order, every Turkish letter survived, the key skills are
// found and nothing looks garbled. cv is what was rendered (the expected
// text); keySkills are skills worth finding (emphasised + posting overlap).
func CheckPDF(ctx context.Context, pdf []byte, cv typst.CV, keySkills []string) (ATSReport, error) {
	text, method, err := pdftext.ExtractRendered(ctx, pdf)
	if err != nil {
		return ATSReport{}, fmt.Errorf(i18n.L("apply.couldNotExtractTextFrom"), err)
	}
	pages, err := pdftext.Pages(pdf)
	if err != nil {
		// Fail closed: an unreadable page tree must not leave pages at 0,
		// which would satisfy the one-page check in ATSFromText. (On the
		// go-pdf extraction path Extract fails on the same files first, but
		// pdftotext can read files the strict go-pdf reader rejects.)
		return ATSReport{}, fmt.Errorf("apply: cannot read PDF page count: %w", err)
	}
	return ATSFromText(text, method, pages, cv, keySkills), nil
}

// ATSFromText is CheckPDF without the extraction (pure, testable).
func ATSFromText(text, method string, pages int, cv typst.CV, keySkills []string) ATSReport {
	r := ATSReport{Method: method, Pages: pages, Text: text, Checks: []ATSCheck{}}
	sq := squash(text)
	add := func(name string, ok bool, detail string) {
		r.Checks = append(r.Checks, ATSCheck{Name: name, OK: ok, Detail: detail})
	}

	add(i18n.L("apply.ats.textExtractable"), len([]rune(strings.TrimSpace(text))) >= 150, i18n.L("apply.ats.chars", len([]rune(text)), method))
	add(i18n.L("apply.ats.pageCount"), pages <= 1, i18n.LN("apply.ats.pages", pages, pages))
	add(i18n.L("apply.ats.nameRead"), cv.Name == "" || hasText(sq, cv.Name), cv.Name)
	for _, c := range cv.Contact {
		if strings.Contains(c.Text, "@") {
			add(i18n.L("apply.ats.emailRead"), strings.Contains(sq, squash(c.Text)), c.Text)
		}
	}

	// Headings must appear, in the order of the template, after the contact block.
	pos, last, order, missing := 0, -1, true, []string{}
	var heads []string
	for _, s := range cv.Sections {
		heads = append(heads, s.Heading)
		i := strings.Index(sq[maxInt(last, 0):], squash(s.Heading))
		if i < 0 {
			if !strings.Contains(sq, squash(s.Heading)) {
				missing = append(missing, s.Heading)
			} else {
				order = false
			}
			continue
		}
		pos = maxInt(last, 0) + i
		last = pos + len(squash(s.Heading))
	}
	add(i18n.L("apply.ats.headings"), len(missing) == 0, strings.Join(heads, " · ")+missingNote(missing))
	add(i18n.L("apply.ats.order"), order, i18n.L("apply.ats.orderDetail"))

	// Entry titles in order (reading order of the body).
	var probes []string
	for _, s := range cv.Sections {
		for _, e := range s.Entries {
			if e.Title != "" {
				probes = append(probes, e.Title)
			}
		}
	}
	probeOK, bad, at := true, "", 0
	for _, p := range probes {
		i, n := findIn(sq[at:], p)
		if i < 0 {
			probeOK, bad = false, p
			break
		}
		at += i + n
	}
	add(i18n.L("apply.ats.entries"), probeOK, contract.FirstNonEmpty(bad, i18n.LN("apply.entries", len(probes), len(probes))))

	// Turkish letters must survive extraction.
	want := map[rune]bool{}
	for _, ch := range CVText(cv) {
		if strings.ContainsRune("ğüşıöçĞÜŞİÖÇâî", ch) {
			want[ch] = true
		}
	}
	var lost []string
	for ch := range want {
		if !strings.ContainsRune(text, ch) {
			lost = append(lost, string(ch))
		}
	}
	add(i18n.L("apply.ats.turkishChars"), len(lost) == 0, contract.FirstNonEmpty(strings.Join(lost, " "), i18n.L("apply.distinctLettersTried", len(want))))

	// The text layer keeps the letters the font cannot draw, the page shows boxes.
	boxes := noGlyph(CVText(cv))
	garbled := strings.Contains(text, "\uFFFD") || strings.Contains(text, "(cid:") || boxes != ""
	add(i18n.L("apply.ats.noGarbled"), !garbled, boxes)

	var lostSkills []string
	for _, s := range keySkills {
		if !hasText(sq, s) {
			lostSkills = append(lostSkills, s)
		}
	}
	add(i18n.L("apply.ats.skills"), len(lostSkills) == 0, contract.FirstNonEmpty(strings.Join(lostSkills, ", "), i18n.LN("apply.ats.skillCount", len(keySkills), len(keySkills))))

	r.OK = true
	for _, c := range r.Checks {
		if !c.OK {
			r.OK = false
		}
	}
	return r
}

// noGlyph lists the characters of s that the fonts inside typst lack: emoji, the
// bullets of Word's symbol fonts, many scripts.
func noGlyph(s string) string {
	var out []string
	for _, r := range s {
		if !unicode.Is(typst.FontGlyphs, r) && !unicode.IsSpace(r) && !unicode.In(r, unicode.Cc, unicode.Cf, unicode.Variation_Selector) && !slices.Contains(out, string(r)) {
			out = append(out, string(r))
		}
	}
	return strings.Join(out, " ")
}

func missingNote(m []string) string {
	if len(m) == 0 {
		return ""
	}
	return " " + i18n.L("apply.ats.missing", strings.Join(m, ", "))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
