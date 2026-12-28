package apply

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// Export extras of an application package: a plain-text CV for copy-paste
// forms, LinkedIn headline/About suggestions grounded on the profile facts,
// and a CV in the other language on request.

// PlainTextCV renders the CV as plain text for forms that only take pasted
// text: no markup, standard headings in capitals, "- " bullets.
func PlainTextCV(cv typst.CV) string {
	var sb strings.Builder
	sb.WriteString(cv.Name + "\n")
	var contact []string
	for _, c := range cv.Contact {
		contact = append(contact, c.Text)
	}
	if len(contact) > 0 {
		sb.WriteString(strings.Join(contact, " | ") + "\n")
	}
	if cv.Summary != "" {
		sb.WriteString("\n" + cv.Summary + "\n")
	}
	for _, s := range cv.Sections {
		sb.WriteString("\n" + upperLang(s.Heading, cv.Lang) + "\n")
		for _, e := range s.Entries {
			head := e.Title
			if e.Subtitle != "" {
				head += ", " + e.Subtitle
			}
			if e.Dates != "" {
				head += " (" + e.Dates + ")"
			}
			sb.WriteString(head + "\n")
			if e.Meta != "" {
				sb.WriteString(e.Meta + "\n")
			}
			for _, b := range e.Bullets {
				sb.WriteString("- " + b + "\n")
			}
		}
		for _, l := range s.Lines {
			if l.Label != "" {
				sb.WriteString(l.Label + ": ")
			}
			sb.WriteString(l.Text + "\n")
		}
		if s.Text != "" {
			sb.WriteString(s.Text + "\n")
		}
	}
	return strings.TrimSpace(sb.String()) + "\n"
}

// upperLang upper-cases with Turkish rules (i -> İ) when lang is "tr".
func upperLang(s, lang string) string {
	if lang == "tr" {
		return strings.ToUpperSpecial(unicode.TurkishCase, s)
	}
	return strings.ToUpper(s)
}

// PlainText is the plain-text CV of the current package.
func (e *Engine) PlainText(ctx context.Context, jobID int64) (string, error) {
	p, _, a, err := e.load(ctx, jobID)
	if err != nil {
		return "", err
	}
	return PlainTextCV(BuildCV(p, a)), nil
}

// ---- LinkedIn --------------------------------------------------------

// LinkedInVersion is part of the LLM cache key: bump it when linkedinSystem
// or the LinkedIn schema below changes.
const LinkedInVersion = "apply-linkedin-v2"

// Limits of the LinkedIn profile fields we suggest for.
const (
	MaxHeadlineChars = 120 // LinkedIn allows 220; shorter reads better
	MaxAboutWords    = 180
)

// LinkedInResult is a headline and About suggestion with validator flags.
type LinkedInResult struct {
	Lang     string   `json:"lang"`
	Headline string   `json:"headline"`
	About    string   `json:"about"`
	FactIDs  []string `json:"factIds"`
	Flags    []Flag   `json:"flags"`
}

var linkedinSchema = json.RawMessage(`{
 "type":"object","additionalProperties":false,
 "required":["headline","about","fact_ids"],
 "properties":{"headline":{"type":"string"},"about":{"type":"string"},"fact_ids":{"type":"array","items":{"type":"string"}}}}`)

func linkedinSystem() string {
	return fmt.Sprintf(`You write a LinkedIn headline and "About" section for a job seeker of any profession and career stage (see CANDIDATE STAGE). Reply with JSON only: {"headline": "...", "about": "...", "fact_ids": [...]}.

Rules:
- Write in the requested LANGUAGE.
- headline: at most %d characters; role or focus plus 2-3 concrete skills or areas, separated by " | ". No emojis, no "aspiring", no slogans.
- about: 70-%d words, first person, three short paragraphs at most: who the candidate is (current or last role, or studies for a student); two or three concrete things from the facts; what kind of work they look for (use TARGET ROLES if given). Plain and specific.
- Use ONLY the FACTS given. Cite the ids of the facts you use in fact_ids. Do not state any number, tool, system, equipment, software, method, licence, employer, project, result, title or date that is not in those facts. Do not claim skill levels or seniority beyond what the facts say.
- FORBIDDEN phrases (and anything like them): %s.`, MaxHeadlineChars, MaxAboutWords, strings.Join(BannedPhrases, "; "))
}

// LinkedIn suggests a headline and About text from the facts that are on the
// CV (education, the CV's bullets and the profile's skills).
func (g *Generator) LinkedIn(ctx context.Context, p *profile.Profile, lang string, bullets []Bullet) (LinkedInResult, error) {
	texts := factTexts(p)
	var sb strings.Builder
	valid := map[string]bool{}
	var allowed []string
	add := func(id, text string) {
		valid[id] = true
		allowed = append(allowed, id)
		fmt.Fprintf(&sb, "[%s] %s\n", id, text)
	}
	for _, id := range letterFactIDs(p) {
		add(id, texts[id])
	}
	seenItem := map[string]bool{}
	for _, b := range citable(p, bullets) {
		if it := parentID(b.FactID); !seenItem[it] {
			seenItem[it] = true
			add(it, texts[it])
		}
		add(b.FactID, b.Text)
	}
	for _, grp := range p.Skills {
		for _, s := range grp.Items {
			add(s.ID, texts[s.ID])
		}
	}
	stage := strings.ReplaceAll(contract.FirstNonEmpty(p.Stage(g.now()), "not stated"), "_", " ")
	user := fmt.Sprintf("LANGUAGE: %s\nCANDIDATE NAME: %s\nCANDIDATE STAGE: %s\nTARGET ROLES: %s\n\nFACTS\n%s",
		model.PromptLanguage(lang), p.Basics.Name, stage, contract.FirstNonEmpty(strings.Join(p.Preferences.TargetRoles, ", "), "(none)"), sb.String())
	task := llm.Task{Class: llm.ClassQuality, Name: "apply_linkedin", PromptVersion: LinkedInVersion, Fresh: g.Fresh, Validate: func(raw json.RawMessage) error {
		var r struct{ Headline, About string }
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if n := len([]rune(r.Headline)); n == 0 || n > MaxHeadlineChars+30 {
			return fmt.Errorf("the headline has %d characters; the limit is %d", n, MaxHeadlineChars)
		}
		if n := WordCount(r.About); n < 30 || n > MaxAboutWords+40 {
			return fmt.Errorf("the about text has %d words; write 70-%d", n, MaxAboutWords)
		}
		return nil
	}}
	resp, err := g.LLM.Run(ctx, task, llm.Request{System: linkedinSystem(), User: user, Schema: linkedinSchema, SchemaName: "linkedin", MaxTokens: 1200, Temperature: temp(0.4)})
	if err != nil {
		return LinkedInResult{}, err
	}
	var r struct {
		Headline string   `json:"headline"`
		About    string   `json:"about"`
		FactIDs  []string `json:"fact_ids"`
	}
	if err := json.Unmarshal(resp.JSON, &r); err != nil {
		return LinkedInResult{}, err
	}
	out := LinkedInResult{Lang: lang, Headline: strings.TrimSpace(noBold(r.Headline)), About: strings.TrimSpace(noBold(r.About)), FactIDs: []string{}}
	seen := map[string]bool{}
	for _, id := range r.FactIDs {
		id = profile.CopiedFactID(id)
		if valid[id] && !seen[id] {
			seen[id] = true
			out.FactIDs = append(out.FactIDs, id)
		}
	}
	out.Flags = LinkedInFlags(p, out, allowed)
	return out, nil
}

// LinkedInFlags validates headline and About against the allowed facts (the
// cited ones count as source; anything else in the profile is a mix-up).
func LinkedInFlags(p *profile.Profile, r LinkedInResult, allowed []string) []Flag {
	lx := NewLexicon(p)
	cited := append(append([]string{}, r.FactIDs...), letterFactIDs(p)...)
	if len(allowed) == 0 {
		cited = append(cited, r.FactIDs...)
	}
	c := corpusFor(p, cited, basicsTexts(p))
	c.ContactIsSource, c.Stated = true, grounding.StatedBy(p, time.Now())
	fl := Check(lx, r.Headline+"\n"+r.About, c)
	// The facts are Turkish and the text may be English (or the reverse):
	// capitalised words such as "Student" or a translated field name look like
	// invented names to the code check, so those drop to warnings. Numbers,
	// technologies and inflated wording keep their severity.
	for i := range fl {
		if fl[i].Kind == FlagProper && fl[i].Severity == SevError {
			fl[i].Severity = SevWarn
			fl[i].Message += " " + i18n.L("apply.mayBeTranslation")
		}
	}
	if n := len([]rune(r.Headline)); n > 220 {
		fl = append(fl, Flag{FlagLength, SevError, fmt.Sprint(n), i18n.L("apply.headlineIsCharactersLinkedinS", n)})
	}
	if len(r.FactIDs) == 0 && strings.TrimSpace(r.About) != "" {
		fl = append(fl, Flag{FlagNoSource, SevWarn, "", i18n.L("apply.textNotLinked")})
	}
	return fl
}

// LinkedIn builds the suggestion for the package's language; fresh asks for
// another one instead of the cached answer.
func (e *Engine) LinkedIn(ctx context.Context, jobID int64, fresh bool) (LinkedInResult, error) {
	p, _, a, err := e.load(ctx, jobID)
	if err != nil {
		return LinkedInResult{}, err
	}
	if err := e.unreadable(a.ProfileVariant); err != nil {
		return LinkedInResult{}, err // it would lack parts
	}
	g := e.generator(ctx)
	g.Fresh = fresh
	return g.LinkedIn(ctx, p, a.Lang, a.Bullets)
}

// ---- CV in the other language -----------------------------------------

// LangVariant is a CV rendered in a language other than the package's.
type LangVariant struct {
	Lang       string       `json:"lang"`
	Path       string       `json:"path"` // the PDF written to the application folder
	Pages      int          `json:"pages"`
	Text       string       `json:"text"` // plain-text CV
	Bullets    []BulletView `json:"bullets"`
	FlagErrors int          `json:"flagErrors"`
	FlagWarns  int          `json:"flagWarns"`
	Warnings   []string     `json:"warnings"`
	Missing    int          `json:"missingLabels"` // profile labels without a variant for the language
}

// LangVariant rewrites the CV's bullets in lang, renders the PDF and writes
// it next to the main one. The package itself is not changed.
func (e *Engine) LangVariant(ctx context.Context, jobID int64, lang string, fresh bool) (LangVariant, error) {
	if lang != "en" && lang != "tr" {
		return LangVariant{}, fmt.Errorf("desteklenmeyen dil: %q", lang)
	}
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return LangVariant{}, err
	}
	if err := e.unreadable(a.ProfileVariant); err != nil {
		return LangVariant{}, err // it would lack parts
	}
	bin, err := e.Binary(ctx)
	if err != nil {
		return LangVariant{}, err
	}
	b2 := a
	if lang != a.Lang {
		var ids []string
		for _, b := range a.Bullets {
			ids = append(ids, b.FactID)
		}
		sel := a.Selection
		sel.FactIDs = ids
		g := e.generator(ctx)
		g.Fresh = fresh
		g.Edited = map[string]string{}
		for _, b := range a.Bullets {
			if b.Edited {
				g.Edited[b.FactID] = b.Text
			}
		}
		bullets, err := g.Rephrase(ctx, p, j, lang, sel)
		if err != nil {
			return LangVariant{}, fmt.Errorf(i18n.L("apply.couldNotTranslateTheBullets"), i18n.L(i18n.KeyLangName(lang)), err)
		}
		if g.Entailment { // as in a package: a translated name is no invented one
			if err := g.Entail(ctx, p, bullets); err != nil {
				slog.Warn("bullets of the other language not checked", "err", err)
			}
		}
		b2.Lang, b2.Bullets = lang, bullets
	}
	cv := BuildCV(p, b2)
	res, err := bin.Render(ctx, cv, pdftext.Pages)
	if err != nil {
		return LangVariant{}, err
	}
	folder := e.folder(j)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return LangVariant{}, err
	}
	path := filepath.Join(folder, PDFFileName(p.Basics.Name, lang))
	if err := os.WriteFile(path, res.PDF, 0o644); err != nil {
		return LangVariant{}, err
	}
	out := LangVariant{Lang: lang, Path: path, Pages: res.Pages, Text: PlainTextCV(cv), Bullets: []BulletView{}, Warnings: summaryWarning(cv), Missing: toTranslate(p, lang)}
	lx := NewLexicon(p)
	idx, _ := FactIndex(p)
	for _, b := range b2.Bullets {
		bv := BulletView{Bullet: b, Master: idx[b.FactID].Text, Item: idx[b.FactID].Item, Flags: nonNil(BulletFlags(p, lx, b))}
		for _, f := range bv.Flags {
			if f.Severity == SevError {
				out.FlagErrors++
			} else {
				out.FlagWarns++
			}
		}
		out.Bullets = append(out.Bullets, bv)
	}
	return out, nil
}

// SetTemplate selects the CV template of a package.
func (e *Engine) SetTemplate(ctx context.Context, jobID int64, tpl string) (*View, error) {
	if tpl != typst.TemplateClassic && tpl != typst.TemplateModern {
		return nil, i18n.NewError("apply.unknownTemplate", tpl)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, err
	}
	a.Template = tpl
	saved, err := e.save(ctx, a)
	if err != nil {
		return nil, err
	}
	v := e.BuildView(ctx, p, j, saved, nil)
	return &v, nil
}

// CheckFromAnswers validates an improved bullet (see profile.Strengthen)
// against the bullet it improves and the user's typed answers: those are its
// only sources, everything else in the profile counts as a mix-up.
func CheckFromAnswers(p *profile.Profile, bulletID, text, evidence string) []Flag {
	c := corpusFor(p, []string{bulletID}, []string{profile.AnswersOf(evidence)})
	return nonNil(Check(NewLexicon(p), text, c))
}
