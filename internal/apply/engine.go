package apply

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/fsx"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pdftext"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/typst"
)

// Settings keys. The typst path key lives in the bottom package as
// model.SettingTypstPath, the single owner of the shared settings keys.
const (
	SettingEntailment = "apply.entailment" // "0" turns the LLM faithfulness check off (default on)
)

// Engine persists and serves application packages. It owns no UI concerns:
// services call it and translate errors.
type Engine struct {
	Store   *store.Store
	Profile func() (*profile.Profile, error)
	Variant func() string // active profile variant slug; nil/empty = default
	LLM     Runner
	DataDir string
	Now     func() time.Time

	mu      sync.Mutex // serialises read-modify-write of application rows
	filesMu sync.Mutex // the texts in the application folders
}

func (e *Engine) variant() string {
	if e.Variant == nil {
		return ""
	}
	return strings.TrimSpace(e.Variant())
}

// loadProfile loads the active profile and the variant slug it belongs to
// back-to-back, so a concurrent switch cannot pair one variant's content with
// another variant's name in a stored package.
func (e *Engine) loadProfile() (*profile.Profile, string, error) {
	p, err := e.Profile()
	if err != nil {
		return nil, "", err
	}
	return p, e.variant(), nil
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Progress reports the stage of a long run.
type Progress func(stage string, step, total int)

// ---- views -----------------------------------------------------------

// JobBrief is the job as the package screen shows it.
type JobBrief struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Company   string `json:"company"`
	URL       string `json:"url"`
	ApplyURL  string `json:"applyUrl"`
	Language  string `json:"language"`
	UserState string `json:"userState"`
}

// BulletView is a CV bullet with what the editor needs next to it.
type BulletView struct {
	Bullet
	Master string `json:"master"` // the master profile text (for the diff)
	Item   string `json:"item"`   // "Role @ Company" or project name
	Flags  []Flag `json:"flags"`
}

// AnswerView is a form answer with validator flags.
type AnswerView struct {
	AnswerItem
	Flags []Flag `json:"flags"`
}

// Addable is a master bullet that is not on the CV yet.
type Addable struct {
	FactID string `json:"factId"`
	Item   string `json:"item"`
	Text   string `json:"text"`
}

// CVItem is a certificate or a project without bullets. It has no text to edit,
// only its place on the CV.
type CVItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	On   bool   `json:"on"`
}

func cvItems(p *profile.Profile, a Application) []CVItem {
	out := []CVItem{}
	add := func(id, name string) {
		out = append(out, CVItem{ID: id, Name: name, On: slices.Contains(a.Selection.FactIDs, id)})
	}
	for _, c := range p.Certifications {
		add(c.ID, profile.Pick(a.Lang, c.Name, c.NameEN, c.NameTR))
	}
	for _, pr := range p.Projects {
		if len(pr.Bullets) == 0 {
			add(pr.ID, profile.Pick(a.Lang, pr.Name, pr.NameEN, pr.NameTR))
		}
	}
	return out
}

// SetItem puts a certificate or a project without bullets on the CV, or takes it off.
func (e *Engine) SetItem(ctx context.Context, jobID int64, id string, on bool) (*View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(cvItems(p, a), func(it CVItem) bool { return it.ID == id }); i >= 0 && cvItems(p, a)[i].On != on {
		ids := slices.DeleteFunc(slices.Clone(a.Selection.FactIDs), func(x string) bool { return x == id })
		if on {
			ids = append(ids, id)
		}
		a.Selection.FactIDs, a.Selection.Edited = ids, true
		if a, err = e.save(ctx, a); err != nil {
			return nil, err
		}
	}
	v := e.BuildView(ctx, p, j, a, nil)
	return &v, nil
}

// View is the whole package screen state.
type View struct {
	Application
	Job         JobBrief     `json:"job"`
	BulletViews []BulletView `json:"bulletViews"`
	LetterFlags []Flag       `json:"letterFlags"`
	LetterWords int          `json:"letterWords"`
	AnswerViews []AnswerView `json:"answerViews"`
	Keywords    []Keyword    `json:"keywords"`
	Addable     []Addable    `json:"addable"`
	Items       []CVItem     `json:"items"`
	Emphasized  []string     `json:"emphasized"` // skill names printed first
	Stale       bool         `json:"stale"`      // the profile changed after generation
	FlagErrors  int          `json:"flagErrors"` // errors across CV, letter, answers
	FlagWarns   int          `json:"flagWarns"`
	Warnings    []string     `json:"warnings"` // soft failures of the last generation, and Notices
	Notices     []string     `json:"notices"`  // what stays true until the user acts: a part is older than its source
	FolderPath  string       `json:"folderPath"`
}

func jobBrief(j model.Job) JobBrief {
	return JobBrief{ID: j.ID, Title: j.Title, Company: j.Company, URL: j.URL, ApplyURL: j.ApplyURL, Language: j.Language, UserState: string(j.UserState)}
}

// BulletFlags validates one CV bullet: text the user kept as the master text
// is trusted; anything else is checked against its source fact. Entailment
// verdicts only count while they refer to the current text.
func BulletFlags(p *profile.Profile, lx *Lexicon, b Bullet) []Flag {
	idx, _ := FactIndex(p)
	f, ok := idx[b.FactID]
	if !ok {
		return []Flag{{FlagNoSource, SevError, b.FactID, i18n.L("apply.sourceFactMissing")}}
	}
	if strings.TrimSpace(b.Text) == "" {
		return nil
	}
	var fl []Flag
	if b.Text != f.Text {
		fl = Check(lx, b.Text, corpusFor(p, []string{b.FactID}, nil))
		// Translating a title-cased term ("Kapasiteli Araç Rotalama Problemi" ->
		// "Capacitated Vehicle Routing Problem") looks like invented names to the
		// code check. When the model check judged this exact text as fully
		// supported, such name flags drop to warnings; numbers, technologies and
		// everything else keep their severity.
		if b.Entail != nil && b.Entail.Hash == TextHash(b.Text) && b.Entail.Verdict == "supported" {
			for i := range fl {
				if fl[i].Kind == FlagProper && fl[i].Severity == SevError {
					fl[i].Severity = SevWarn
					fl[i].Message += " " + i18n.L("apply.modelFoundConsistent")
				}
			}
		}
		if n := WordCount(b.Text); n > 32 {
			fl = append(fl, Flag{FlagLength, SevWarn, fmt.Sprint(n), i18n.L("apply.wordsTooLongForA2", n)})
		}
		if b.Entail != nil && b.Entail.Hash == TextHash(b.Text) {
			switch b.Entail.Verdict {
			case "unsupported":
				fl = append(fl, Flag{FlagEntail, SevError, "", i18n.L("apply.modelUnsupported") + " " + b.Entail.Reason})
			case "partial":
				fl = append(fl, Flag{FlagEntail, SevWarn, "", i18n.L("apply.modelPartial") + " " + b.Entail.Reason})
			}
		}
	}
	return fl
}

// BuildView assembles the screen state from the stored application.
func (e *Engine) BuildView(ctx context.Context, p *profile.Profile, j model.Job, a Application, warnings []string) View {
	lx := NewLexicon(p)
	idx, order := FactIndex(p)
	v := View{Application: a, Job: jobBrief(j), Warnings: warnings, Stale: a.ProfileVersion != profile.MatchVersion(p),
		BulletViews: []BulletView{}, AnswerViews: []AnswerView{}, Addable: []Addable{}, Items: cvItems(p, a), Emphasized: []string{}}
	inCV := map[string]bool{}
	for _, b := range a.Bullets {
		inCV[b.FactID] = true
		bv := BulletView{Bullet: b, Master: idx[b.FactID].Text, Item: idx[b.FactID].Item}
		bv.Flags = BulletFlags(p, lx, b)
		v.BulletViews = append(v.BulletViews, bv)
	}
	for _, id := range order {
		if !inCV[id] {
			f := idx[id]
			v.Addable = append(v.Addable, Addable{FactID: id, Item: f.Item, Text: f.Text})
		}
	}
	v.LetterWords = WordCount(a.Letter.Text)
	v.LetterFlags = []Flag{}
	if strings.TrimSpace(a.Letter.Text) != "" {
		v.LetterFlags = LetterFlags(p, j, a.Letter)
	}
	for _, an := range a.Answers {
		v.AnswerViews = append(v.AnswerViews, AnswerView{AnswerItem: an, Flags: nonNil(AnswerFlags(p, j, an))})
	}
	cv := BuildCV(p, a)
	cvText := CVText(cv)
	v.Keywords = Keywords(p, j, cvText)
	skillName := map[string]string{}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			skillName[s.ID] = profile.Pick(a.Lang, s.Name, s.NameEN, s.NameTR)
		}
	}
	for _, id := range a.Selection.Skills {
		if n := skillName[id]; n != "" {
			v.Emphasized = append(v.Emphasized, n)
		}
	}
	count := func(fs []Flag) {
		for _, f := range fs {
			if f.Severity == SevError {
				v.FlagErrors++
			} else {
				v.FlagWarns++
			}
		}
	}
	for _, b := range v.BulletViews {
		count(b.Flags)
	}
	count(v.LetterFlags)
	for _, an := range v.AnswerViews {
		count(an.Flags)
	}
	v.FolderPath = e.folder(j)
	v.Notices = notices(a, v.Stale, j.UserState.IsApplied())
	if a.Status != StatusApplied && !j.UserState.IsApplied() && e.orphaned(p, j, a) {
		v.Notices = append(v.Notices, i18n.L("apply.variantDeleted", a.ProfileVariant))
	}
	if err := e.unreadable(a.ProfileVariant); err != nil {
		v.Notices = append(v.Notices, err.Error())
	}
	v.Warnings = append(v.Warnings, v.Notices...)
	if n := toTranslate(p, a.Lang); n > 0 {
		v.Warnings = append(v.Warnings, i18n.LN("apply.profileLabelsSchoolDepartmentRole", n, n, i18n.L(i18n.KeyLangName(a.Lang))))
	}
	v.Warnings = append(v.Warnings, summaryWarning(cv)...)
	return v
}

// notices tells which parts of a package not sent yet are older than the profile or the
// posting. "Profile changed" covers the letter while the CV is old as well.
func notices(a Application, stale, applied bool) []string {
	out := []string{}
	if applied || a.Status == StatusApplied {
		return out
	}
	letter := strings.TrimSpace(a.Letter.Text) != ""
	if letter && !stale && a.Letter.ProfileVersion != "" && a.Letter.ProfileVersion != a.ProfileVersion {
		out = append(out, i18n.L("apply.letterOlder"))
	}
	var parts []string
	for _, p := range []struct {
		bit  int
		key  string
		used bool
	}{{partCV, "apply.partCV", true}, {partLetter, "apply.partLetter", letter},
		{partAnswers, "apply.partAnswers", slices.ContainsFunc(a.Answers, func(an AnswerItem) bool { return an.Source == SourceGenerated })}} {
		if p.used && a.PostingChanged&p.bit != 0 {
			parts = append(parts, i18n.L(p.key))
		}
	}
	if len(parts) > 0 {
		out = append(out, i18n.L("apply.postingRewritten", strings.Join(parts, ", ")))
	}
	return out
}

func nonNil(f []Flag) []Flag {
	if f == nil {
		return []Flag{}
	}
	return f
}

// ---- persistence helpers ---------------------------------------------

func rowToApp(r model.ApplicationRow) (Application, error) {
	a := Application{ID: r.ID, JobID: r.JobID, Status: r.Status, Lang: r.Lang, Template: typst.NormTemplate(r.Template), ProfileVersion: r.ProfileVersion, ProfileVariant: r.ProfileVariant, PDFPath: r.PDFPath, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, PostingChanged: r.PostingChanged}
	for _, f := range []struct {
		raw string
		dst any
	}{{r.Selection, &a.Selection}, {r.Bullets, &a.Bullets}, {r.Letter, &a.Letter}, {r.Answers, &a.Answers}} {
		if strings.TrimSpace(f.raw) == "" {
			continue
		}
		if err := json.Unmarshal([]byte(f.raw), f.dst); err != nil {
			return a, fmt.Errorf(i18n.L("apply.applicationRecordIsCorrupt"), err)
		}
	}
	for i := range a.Answers { // stored in the language of the day
		a.Answers[i].Note = i18n.Relocalize(a.Answers[i].Note, "apply.note.")
	}
	if a.Bullets == nil {
		a.Bullets = []Bullet{}
	}
	if a.Answers == nil {
		a.Answers = []AnswerItem{}
	}
	if a.Selection.FactIDs == nil {
		a.Selection.FactIDs = []string{}
	}
	if a.Selection.Skills == nil {
		a.Selection.Skills = []string{}
	}
	if a.Letter.FactIDs == nil {
		a.Letter.FactIDs = []string{}
	}
	return a, nil
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func appToRow(a Application) model.ApplicationRow {
	enc := mustJSON
	return model.ApplicationRow{ID: a.ID, JobID: a.JobID, Status: a.Status, Lang: a.Lang, Template: typst.NormTemplate(a.Template), Selection: enc(a.Selection), Bullets: enc(a.Bullets),
		Letter: enc(a.Letter), Answers: enc(a.Answers), ProfileVersion: a.ProfileVersion, ProfileVariant: a.ProfileVariant, PDFPath: a.PDFPath, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt, PostingChanged: a.PostingChanged}
}

func (e *Engine) load(ctx context.Context, jobID int64) (*profile.Profile, model.Job, Application, error) {
	p, err := e.Profile()
	if err != nil {
		return nil, model.Job{}, Application{}, fmt.Errorf(i18n.L("apply.couldNotReadTheProfile"), err)
	}
	j, err := e.Store.GetJob(ctx, jobID)
	if err != nil {
		return nil, j, Application{}, err
	}
	row, err := e.Store.GetApplication(ctx, jobID)
	if err != nil {
		return p, j, Application{}, err
	}
	a, err := rowToApp(row)
	p, own := e.profileOf(p, a.ProfileVariant)
	// What the bank and the profile answer follows them (a new pay, a start date that has
	// passed), until it is sent; another variant's answers are not those of this package.
	if err == nil && a.Status != StatusApplied && !j.UserState.IsApplied() && own {
		was := a.Answers
		a.Answers = refreshAnswers(e.fallbackAnswers(p, j, a.Lang), was)
		// Stored as well: marked as applied elsewhere, it keeps what was shown and sent.
		if now := mustJSON(a.Answers); now != mustJSON(was) {
			if err := e.Store.ReplaceAnswers(ctx, jobID, row.Answers, now); err != nil {
				slog.Warn("answers of the profile not stored", "job", jobID, "err", err)
			}
		}
	}
	return p, j, a, err
}

// profileOf returns the profile of a variant: active when that is the variant in use, else
// the one in its file. ok is false when there is none, and active stands in for it. A
// package belongs to its variant: the active one may lack experience its CV has.
func (e *Engine) profileOf(active *profile.Profile, variant string) (p *profile.Profile, ok bool) {
	if sameVariant(variant, e.variant()) {
		return active, true
	}
	if e.DataDir == "" {
		return active, false
	}
	p, err := profile.File{Path: filepath.Join(e.DataDir, profile.FileName)}.LoadVariant(cmp.Or(variant, profile.DefaultVariant))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Warn("variant of a package not read", "variant", variant, "err", err)
		}
		return active, false
	}
	return p, true
}

// unreadable is the error of a package whose variant is there but cannot be read, as after
// a typo made in an editor. Nothing is made for it with the profile that stands in.
func (e *Engine) unreadable(variant string) error {
	if e.DataDir == "" || sameVariant(variant, e.variant()) {
		return nil
	}
	name := cmp.Or(variant, profile.DefaultVariant)
	_, err := profile.File{Path: filepath.Join(e.DataDir, profile.FileName)}.LoadVariant(name)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return i18n.NewError("apply.variantUnreadable", name)
}

// orphaned reports a package whose variant was deleted while answers the bank or the profile
// gave it differ from those of the active profile. They are told, not replaced: the active
// profile may ask for another pay.
func (e *Engine) orphaned(p *profile.Profile, j model.Job, a Application) bool {
	if e.DataDir == "" || sameVariant(a.ProfileVariant, e.variant()) || sameVariant(a.ProfileVariant, "") {
		return false
	}
	if (profile.File{Path: filepath.Join(e.DataDir, profile.FileName)}).HasVariant(a.ProfileVariant) {
		return false
	}
	return mustJSON(refreshAnswers(e.fallbackAnswers(p, j, a.Lang), a.Answers)) != mustJSON(a.Answers)
}

func sameVariant(a, b string) bool {
	return cmp.Or(a, profile.DefaultVariant) == cmp.Or(b, profile.DefaultVariant)
}

func (e *Engine) save(ctx context.Context, a Application) (Application, error) {
	row, err := e.Store.SaveApplication(ctx, appToRow(a))
	if err != nil {
		return a, err
	}
	return rowToApp(row)
}

// Get returns the package view of a job, or (nil, nil) when none exists.
func (e *Engine) Get(ctx context.Context, jobID int64) (*View, error) {
	p, j, a, err := e.load(ctx, jobID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := e.BuildView(ctx, p, j, a, nil)
	return &v, nil
}

// ---- generation ------------------------------------------------------

func (e *Engine) generator(ctx context.Context) *Generator {
	on := true
	if v, err := e.Store.GetSetting(ctx, SettingEntailment); err == nil && v == "0" {
		on = false
	}
	return &Generator{LLM: e.LLM, Now: e.Now, Entailment: on}
}

// errLocal stands for the parts a package without a provider does not write.
var errLocal = errors.New("no provider")

// ErrNoProfile is returned when the master profile has nothing to select from.
var ErrNoProfile = i18n.NewError("apply.theProfileIsEmptyEnter")

// GenerateCV runs selection, rephrase and (optionally) the entailment check.
func (g *Generator) GenerateCV(ctx context.Context, p *profile.Profile, j model.Job, lang string, progress Progress) (Selection, []Bullet, []string, error) {
	var warns []string
	if progress != nil {
		progress(i18n.L("apply.progress.selecting"), 1, 5)
	}
	sel, err := g.Select(ctx, p, j)
	if err != nil {
		return sel, nil, nil, fmt.Errorf(i18n.L("apply.factSelectionFailed"), err)
	}
	if progress != nil {
		progress(i18n.L("apply.progress.rewriting"), 2, 5)
	}
	bullets, err := g.Rephrase(ctx, p, j, lang, sel)
	if err != nil {
		return sel, nil, nil, fmt.Errorf(i18n.L("apply.couldNotRewriteTheBullets"), err)
	}
	if g.Entailment {
		if progress != nil {
			progress(i18n.L("apply.progress.verifying"), 3, 5)
		}
		if err := g.Entail(ctx, p, bullets); err != nil {
			warns = append(warns, i18n.L("apply.verifyFailed", err.Error()))
		}
	}
	return sel, bullets, warns, nil
}

// Generate builds a complete package (replacing an existing one) and returns
// its view. Letter and answers fail softly: the CV is stored either way and
// the failure is reported in View.Warnings.
func (e *Engine) Generate(ctx context.Context, jobID int64, lang, note string, progress Progress) (*View, error) {
	return e.generate(ctx, jobID, lang, note, !e.hasProvider(ctx), progress)
}

// GenerateLocal builds a package without any provider: the profile's own
// bullets, chosen by the words they share with the posting, and the answers
// the profile already holds. The letter is left to the user; note is kept for it.
func (e *Engine) GenerateLocal(ctx context.Context, jobID int64, lang, note string) (*View, error) {
	return e.generate(ctx, jobID, lang, note, true, nil)
}

// hasProvider reports whether a provider is chosen for writing applications.
func (e *Engine) hasProvider(ctx context.Context) bool {
	return llm.HasRoute(ctx, e.LLM, llm.ClassQuality)
}

// HasProvider is hasProvider for the UI.
func (e *Engine) HasProvider(ctx context.Context) bool { return e.hasProvider(ctx) }

func (e *Engine) generate(ctx context.Context, jobID int64, lang, note string, local bool, progress Progress) (*View, error) {
	p, variant, err := e.loadProfile()
	if err != nil {
		return nil, fmt.Errorf(i18n.L("apply.couldNotReadTheProfile"), err)
	}
	if p.Empty() {
		return nil, ErrNoProfile
	}
	j, err := e.Store.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if lang != "tr" && lang != "en" {
		lang = j.WritingLanguage()
	}
	from := j.DescriptionText
	g := e.generator(ctx)
	if _, err := e.Store.GetApplication(ctx, jobID); err == nil {
		g.Fresh = true // replacing an existing package
	}
	var sel Selection
	var bullets []Bullet
	var warns []string
	if local {
		sel, bullets = LocalCV(p, j)
		warns = append(warns, i18n.L("apply.localCV"))
	} else if sel, bullets, warns, err = g.GenerateCV(ctx, p, j, lang, progress); err != nil {
		return nil, err
	}
	a := Application{JobID: jobID, Status: StatusDraft, Lang: lang, Selection: sel, Bullets: bullets, ProfileVersion: profile.MatchVersion(p), ProfileVariant: variant,
		Letter: Letter{FactIDs: []string{}}, Answers: []AnswerItem{}}

	var letterErr, answersErr error
	if local {
		// Like failed calls: what an earlier package has in this language stays.
		letterErr, answersErr = errLocal, errLocal
		a.Answers = e.fallbackAnswers(p, j, lang)
	} else {
		if progress != nil {
			progress(i18n.L("apply.progress.letter"), 4, 5)
		}
		var l Letter
		if l, letterErr = g.Letter(ctx, p, j, lang, bullets, sel, note); letterErr != nil {
			warns = append(warns, i18n.L("apply.letterFailed", letterErr.Error()))
		} else {
			a.Letter = l
			a.Letter.ProfileVersion = a.ProfileVersion
		}
		if progress != nil {
			progress(i18n.L("apply.progress.answers"), 5, 5)
		}
		var ans []AnswerItem
		if ans, answersErr = g.Answers(ctx, p, j, lang, bullets, sel); answersErr != nil {
			warns = append(warns, i18n.L("apply.answersFailed", answersErr.Error()))
			a.Answers = e.fallbackAnswers(p, j, lang)
		} else {
			a.Answers = ans
		}
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	// The job may have been merged into another one meanwhile, which then stands
	// for it. A package the other one already has is not replaced.
	if kept, err := e.Store.KeptJob(ctx, jobID); err == nil && kept != jobID {
		if _, err := e.Store.GetApplication(ctx, kept); err == nil {
			return nil, i18n.NewError("store.theseJobsAreAlreadyMerged")
		}
		if j, err = e.Store.GetJob(ctx, kept); err != nil {
			return nil, err
		}
		from = "" // the other copy has its own words
		jobID, a.JobID = kept, kept
	}
	// Read after the model calls: the user may have changed them meanwhile.
	if row, err := e.Store.GetApplication(ctx, jobID); err == nil { // keep status and creation time
		if old, err := rowToApp(row); err == nil {
			a.ID, a.Status, a.CreatedAt, a.Template = old.ID, old.Status, old.CreatedAt, old.Template
			// What could not be written again stays, unless it is in another language.
			if letterErr != nil && old.Lang == lang {
				a.Letter = old.Letter
				a.Letter.ProfileVersion = cmp.Or(a.Letter.ProfileVersion, old.ProfileVersion)
				a.PostingChanged |= old.PostingChanged & partLetter
			}
			if answersErr != nil && old.Lang == lang && len(old.Answers) > 0 {
				a.Answers = keepWritten(e.fallbackAnswers(p, j, lang), old.Answers)
				a.PostingChanged |= old.PostingChanged & partAnswers
			}
		}
	}
	if letterErr != nil && note != "" {
		a.Letter.setNote(note) // typed by the user, for the next try
	}
	if cur, err := e.Store.GetJob(ctx, jobID); err == nil {
		j.UserState = cur.UserState
		if store.Rewritten(from, cur.DescriptionText) { // while the model was writing
			a.PostingChanged = partCV | partLetter | partAnswers
		}
	}
	saved, err := e.save(ctx, a)
	if err != nil {
		return nil, err
	}
	if j.UserState == model.StateNew || j.UserState == model.StateSaved || j.UserState == "" {
		_ = e.Store.SetUserState(ctx, jobID, model.StatePreparing)
		j.UserState = model.StatePreparing
	}
	v := e.BuildView(ctx, p, j, saved, warns)
	return &v, nil
}

// fallbackAnswers lists the questions without generated text (bank and
// profile answers only), used when the model call failed.
func (e *Engine) fallbackAnswers(p *profile.Profile, j model.Job, lang string) []AnswerItem {
	out, _ := baseAnswers(p, j, lang, e.now())
	return out
}

// keepWritten fills fresh, the answers the bank and the profile give, with
// what old has and they do not: the user's own text and generated text. What the
// bank or the profile gave earlier and no longer does goes.
func keepWritten(fresh, old []AnswerItem) []AnswerItem {
	for i, f := range fresh {
		for _, o := range old {
			if o.Key == f.Key && strings.TrimSpace(o.Text) != "" && (o.Source == SourceUser || strings.TrimSpace(f.Text) == "" && o.Source != SourceBank && o.Source != SourceProfile) {
				fresh[i] = o
			}
		}
	}
	// What the user wrote stays also when the posting no longer asks for it.
	for _, o := range old {
		if o.Source == SourceUser && strings.TrimSpace(o.Text) != "" && !slices.ContainsFunc(fresh, func(f AnswerItem) bool { return f.Key == o.Key }) {
			fresh = append(fresh, o)
		}
	}
	return fresh
}

// refreshAnswers replaces the answers in old that the bank or the profile gave by
// what they give now, also by nothing, and fills the open ones. One the user emptied stays.
func refreshAnswers(fresh, old []AnswerItem) []AnswerItem {
	out := slices.Clone(old)
	for i, o := range out {
		if o.Source != SourceBank && o.Source != SourceProfile && !o.Open {
			continue
		}
		if k := slices.IndexFunc(fresh, func(f AnswerItem) bool { return f.Key == o.Key }); k >= 0 && (!o.Open || strings.TrimSpace(fresh[k].Text) != "") {
			out[i] = fresh[k]
		}
	}
	return out
}

// Regenerate rebuilds one section ("cv", "letter" or "answers") from scratch.
// The caller asks the user to confirm first: edits in that section are lost.
func (e *Engine) Regenerate(ctx context.Context, jobID int64, section, note string, progress Progress) (*View, error) {
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, err
	}
	// A new CV is of the variant in use, and the package with it. A letter or answers go
	// with the CV there is, unless its variant was deleted.
	variant := a.ProfileVariant
	if active, now, err := e.loadProfile(); err != nil {
		return nil, err
	} else if section == "cv" {
		p, variant = active, now
	} else if err := e.unreadable(variant); err != nil {
		return nil, err
	} else if _, ok := e.profileOf(active, variant); !ok && section == "answers" {
		variant = now
	}
	a.ProfileVariant = variant
	g := e.generator(ctx)
	g.Fresh = true
	var warns []string
	switch section {
	case "cv":
		if !e.hasProvider(ctx) {
			a.Selection, a.Bullets = LocalCV(p, j)
			warns = append(warns, i18n.L("apply.localCV"))
		} else if a.Selection, a.Bullets, warns, err = g.GenerateCV(ctx, p, j, a.Lang, progress); err != nil {
			return nil, err
		}
		a.ProfileVersion = profile.MatchVersion(p)
	case "letter":
		l, err := g.Letter(ctx, p, j, a.Lang, a.Bullets, a.Selection, note)
		if err != nil {
			return nil, fmt.Errorf(i18n.L("apply.couldNotGenerateTheCover"), err)
		}
		a.Letter = l
		a.Letter.ProfileVersion = profile.MatchVersion(p)
	case "answers":
		if !e.hasProvider(ctx) {
			a.Answers = keepWritten(e.fallbackAnswers(p, j, a.Lang), a.Answers)
			break
		}
		ans, err := g.Answers(ctx, p, j, a.Lang, a.Bullets, a.Selection)
		if err != nil {
			return nil, fmt.Errorf(i18n.L("apply.couldNotGenerateTheForm"), err)
		}
		a.Answers = ans
	default:
		return nil, i18n.NewError("apply.unknownSection", section)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	// The model call takes minutes. Reload, and replace only the regenerated
	// section, so edits made meanwhile survive and a deleted package stays deleted.
	gen, from, wrote := a, j.DescriptionText, p
	if p, j, a, err = e.load(ctx, jobID); err != nil {
		return nil, err
	}
	written := func(part int) { // unless the posting was rewritten during the call
		if !store.Rewritten(from, j.DescriptionText) {
			a.PostingChanged &^= part
		}
	}
	a.ProfileVariant = variant
	if active, err := e.Profile(); err != nil {
		return nil, err
	} else if q, ok := e.profileOf(active, variant); ok {
		p = q
	} else {
		p = wrote
	}
	switch section {
	case "cv":
		// The banner "profile changed" goes with this version, so what the profile
		// answers follows it, and an older letter is told.
		a.Letter.ProfileVersion = cmp.Or(a.Letter.ProfileVersion, a.ProfileVersion)
		written(partCV)
		a.Selection, a.Bullets, a.ProfileVersion = gen.Selection, gen.Bullets, gen.ProfileVersion
		a.Answers = refreshAnswers(e.fallbackAnswers(p, j, a.Lang), a.Answers)
	case "letter":
		a.Letter = gen.Letter
		written(partLetter)
	case "answers":
		a.Answers = gen.Answers
		if e.hasProvider(ctx) { // else the written ones stayed
			written(partAnswers)
		}
	}
	saved, err := e.save(ctx, a)
	if err != nil {
		return nil, err
	}
	v := e.BuildView(ctx, p, j, saved, warns)
	return &v, nil
}

// ---- user edits (always win) -----------------------------------------

// BulletEdit is the editor's state of one CV bullet.
type BulletEdit struct {
	FactID string `json:"factId"`
	Text   string `json:"text"`
}

func firstNonBlank(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// SaveCV stores the edited bullet list: order, removals, additions from the
// master and rewritten text. Unknown fact IDs are ignored.
func (e *Engine) SaveCV(ctx context.Context, jobID int64, edits []BulletEdit) (*View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, err
	}
	idx, _ := FactIndex(p)
	old := map[string]Bullet{}
	for _, b := range a.Bullets {
		old[b.FactID] = b
	}
	var next []Bullet
	seen := map[string]bool{}
	for _, ed := range edits {
		f, ok := idx[ed.FactID]
		if o, kept := old[ed.FactID]; !ok && kept {
			// The active variant lacks the fact, but the package has it.
			f = FactInfo{ID: o.FactID, Text: firstNonBlank(o.Generated, o.Text)}
		} else if !ok || f.IsItem {
			continue
		}
		if seen[ed.FactID] {
			continue
		}
		seen[ed.FactID] = true
		text := strings.Join(strings.Fields(ed.Text), " ")
		if text == "" {
			text = f.Text
		}
		b := old[ed.FactID]
		if b.FactID == "" {
			b = Bullet{FactID: ed.FactID}
		}
		b.Text = text
		baseline := b.Generated
		if baseline == "" {
			baseline = f.Text
		}
		b.Edited = text != baseline
		if !ok && b.Generated == "" { // the profile text to compare with is not here
			b.Edited = old[ed.FactID].Edited || text != old[ed.FactID].Text
		}
		next = append(next, b)
	}
	if !slices.EqualFunc(a.Bullets, next, func(x, y Bullet) bool { return x.FactID == y.FactID }) {
		a.Selection.Edited = true
	}
	if !slices.EqualFunc(a.Bullets, next, func(x, y Bullet) bool { return x.FactID == y.FactID && x.Text == y.Text }) {
		a.PostingChanged &^= partCV // read and corrected by the user, as a letter
	}
	a.Bullets = next
	// Keep the selection in step: bullets in editor order, certifications and bare items kept.
	var ids []string
	for _, b := range next {
		ids = append(ids, b.FactID)
	}
	for _, id := range a.Selection.FactIDs {
		_, bullet := old[id]
		if f, ok := idx[id]; ok && f.IsItem || !ok && !bullet || strings.HasPrefix(id, "cert.") {
			ids = append(ids, id)
		}
	}
	a.Selection.FactIDs = ids
	saved, err := e.save(ctx, a)
	if err != nil {
		return nil, err
	}
	v := e.BuildView(ctx, p, j, saved, nil)
	return &v, nil
}

// SaveLetter stores the letter text typed by the user.
func (e *Engine) SaveLetter(ctx context.Context, jobID int64, text string) (*View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if text != a.Letter.Text {
		a.Letter.Text, a.Letter.Edited = text, true
		a.PostingChanged &^= partLetter // read and corrected by the user
		if v := profile.MatchVersion(p); v == a.ProfileVersion {
			a.Letter.ProfileVersion = v
		}
	}
	saved, err := e.save(ctx, a)
	if err != nil {
		return nil, err
	}
	v := e.BuildView(ctx, p, j, saved, nil)
	return &v, nil
}

// SaveNote stores the motivation note for the next letter; the letter stays as it is.
func (e *Engine) SaveNote(ctx context.Context, jobID int64, note string) (*View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, err
	}
	a.Letter.setNote(note)
	saved, err := e.save(ctx, a)
	if err != nil {
		return nil, err
	}
	v := e.BuildView(ctx, p, j, saved, nil)
	return &v, nil
}

// AnswerEdit is the editor's state of one answer.
type AnswerEdit struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// SaveAnswers stores edited answers; an answer the user changed becomes his own.
func (e *Engine) SaveAnswers(ctx context.Context, jobID int64, edits []AnswerEdit) (*View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, err
	}
	for _, ed := range edits {
		for i := range a.Answers {
			if a.Answers[i].Key == ed.Key && a.Answers[i].Text != ed.Text {
				a.Answers[i].Text = ed.Text
				a.Answers[i].Source, a.Answers[i].Open = SourceUser, false
				if strings.TrimSpace(ed.Text) == "" {
					a.Answers[i].Source = SourceEmpty
				}
			}
		}
	}
	saved, err := e.save(ctx, a)
	if err != nil {
		return nil, err
	}
	v := e.BuildView(ctx, p, j, saved, nil)
	return &v, nil
}

// SetStatus moves the package through draft, ready and applied. "applied"
// also marks the job as applied; leaving "applied" returns the job to
// "preparing". Nothing is ever submitted: this records what the user did.
func (e *Engine) SetStatus(ctx context.Context, jobID int64, status string) (*View, error) {
	if !ValidStatus(status) {
		return nil, i18n.NewError("apply.invalidStatus", status)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p, j, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, err
	}
	was := a.Status
	a.Status = status
	saved, err := e.save(ctx, a)
	if err != nil {
		return nil, err
	}
	switch {
	case status == StatusApplied:
		// A job already past "applied" in the tracker must not be dragged
		// backwards by marking the package again.
		if !j.UserState.IsApplied() {
			err = e.Store.SetUserState(ctx, jobID, model.StateApplied)
			j.UserState = model.StateApplied
		}
	case was == StatusApplied && j.UserState == model.StateApplied:
		err = e.Store.SetUserState(ctx, jobID, model.StatePreparing)
		j.UserState = model.StatePreparing
	}
	if err != nil {
		return nil, err
	}
	v := e.BuildView(ctx, p, j, saved, nil)
	return &v, nil
}

// Delete removes the stored package (files in the folder stay).
func (e *Engine) Delete(ctx context.Context, jobID int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.Store.DeleteApplication(ctx, jobID)
}

// ---- rendering -------------------------------------------------------

// Binary locates typst (custom path from settings, else detection, else the
// copy the app installed in DataDir).
func (e *Engine) Binary(ctx context.Context) (typst.Binary, error) {
	custom, _ := e.Store.GetSetting(ctx, model.SettingTypstPath)
	return typst.FindIn(custom, e.DataDir)
}

// PreviewResult is the live preview: PNG data URLs, one per page.
type PreviewResult struct {
	Images   []string `json:"images"`
	Pages    int      `json:"pages"`
	FontSize float64  `json:"fontSize"`
	Warning  string   `json:"warning"`
}

// Preview renders the current CV to PNG pages.
func (e *Engine) Preview(ctx context.Context, jobID int64) (PreviewResult, error) {
	p, _, a, err := e.load(ctx, jobID)
	if err != nil {
		return PreviewResult{}, err
	}
	bin, err := e.Binary(ctx)
	if err != nil {
		return PreviewResult{}, err
	}
	imgs, res, err := bin.PNG(ctx, BuildCV(p, a), 110, pdftext.Pages)
	if err != nil {
		return PreviewResult{}, err
	}
	out := PreviewResult{Images: []string{}, Pages: len(imgs), FontSize: res.FontSize}
	for _, im := range imgs {
		out.Images = append(out.Images, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(im))
	}
	if res.Pages > 1 {
		out.Warning = i18n.L("apply.theCvRunsToPages", res.Pages)
	}
	return out, nil
}

// RenderPDF renders the current CV to PDF.
func (e *Engine) RenderPDF(ctx context.Context, jobID int64) ([]byte, typst.CV, Application, error) {
	p, _, a, err := e.load(ctx, jobID)
	if err != nil {
		return nil, typst.CV{}, a, err
	}
	if err := e.unreadable(a.ProfileVariant); err != nil {
		return nil, typst.CV{}, a, err // it would lack parts
	}
	bin, err := e.Binary(ctx)
	if err != nil {
		return nil, typst.CV{}, a, err
	}
	cv := BuildCV(p, a)
	res, err := bin.Render(ctx, cv, pdftext.Pages)
	return res.PDF, cv, a, err
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string, max int) string {
	s = strings.Trim(slugRe.ReplaceAllString(textnorm.Fold(s), "-"), "-")
	if len(s) > max {
		s = strings.Trim(s[:max], "-")
	}
	if s == "" {
		s = "x"
	}
	return s
}

func (e *Engine) folder(j model.Job) string {
	return filepath.Join(e.DataDir, "applications", fmt.Sprintf("%s-%s-%d", slug(j.Company, 30), slug(j.Title, 40), j.ID))
}

// WriteFiles renders the PDF and writes cv, letter and answers into the
// application folder; it returns the folder and the PDF path and records the
// PDF path on the application.
func (e *Engine) WriteFiles(ctx context.Context, jobID int64) (folder, pdfPath string, err error) {
	pdf, _, a, err := e.RenderPDF(ctx, jobID)
	if err != nil {
		return "", "", err
	}
	p, j, _, err := e.load(ctx, jobID)
	if err != nil {
		return "", "", err
	}
	folder = e.folder(j)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", "", err
	}
	pdfPath = filepath.Join(folder, PDFFileName(p.Basics.Name, a.Lang))
	if err := fsx.WriteFile(pdfPath, pdf, 0o644); err != nil {
		return "", "", err
	}
	var form strings.Builder
	for _, an := range a.Answers {
		if strings.TrimSpace(an.Text) != "" {
			form.WriteString(an.Question + "\n" + an.Text + "\n\n")
		}
	}
	letter := ""
	if strings.TrimSpace(a.Letter.Text) != "" {
		letter = a.Letter.Text + "\n"
	}
	// The user sends these files on, so an old text must not stay behind unnoticed. One
	// finished in an editor stays under another name.
	e.filesMu.Lock()
	defer e.filesMu.Unlock()
	record := filepath.Join(folder, writtenFile)
	written := map[string]string{}
	if b, err := fsx.ReadFile(record); err == nil {
		_ = json.Unmarshal(b, &written)
	}
	for _, f := range [][2]string{{"cv-metin.txt", PlainTextCV(BuildCV(p, a))}, {"on-yazi.txt", letter}, {"form-cevaplari.txt", form.String()}} {
		path := filepath.Join(folder, f[0])
		if b, err := fsx.ReadFile(path); err == nil && string(b) != f[1] && TextHash(string(b)) != written[f[0]] {
			if err := setAside(path); err != nil {
				return "", "", err
			}
		}
		if err := writeSection(path, f[1]); err != nil {
			return "", "", err
		}
		written[f[0]] = TextHash(f[1])
	}
	if b, err := json.Marshal(written); err == nil {
		if err := fsx.WriteFile(record, b, 0o644); err != nil {
			return "", "", err
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if cur, err := e.Store.GetApplication(ctx, jobID); err == nil {
		cur.PDFPath = pdfPath
		if _, err := e.Store.SaveApplication(ctx, cur); err != nil {
			slog.Warn("PDF path not saved", "job", jobID, "err", err)
		}
	}
	return folder, pdfPath, nil
}

// writtenFile holds the hashes of the texts WriteFiles wrote into a folder.
const writtenFile = ".vardiya.json"

// setAside renames a file to the first free "name (1).ext".
func setAside(path string) error {
	ext := filepath.Ext(path)
	for n := 1; ; n++ {
		to := fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(path, ext), n, ext)
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			return fsx.Rename(path, to)
		} else if err != nil {
			return err
		}
	}
}

// writeSection writes text to path; an empty section removes the file of an
// earlier export.
func writeSection(path, text string) error {
	if text != "" {
		return fsx.WriteFile(path, []byte(text), 0o644)
	}
	if err := fsx.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// latin spells the letters that are no base letter with a mark.
var latin = strings.NewReplacer("Ł", "L", "ł", "l", "Ø", "O", "ø", "o", "Đ", "D", "đ", "d", "Ð", "D", "ð", "d", "Þ", "Th", "þ", "th",
	"Ə", "E", "ə", "e", "Æ", "Ae", "æ", "ae", "Œ", "Oe", "œ", "oe", "ß", "ss", "ẞ", "SS")

// PDFFileName is "<Name>-CV-<lang>.pdf" with an ASCII-safe name. A name in
// another script keeps its letters: every file system takes them.
func PDFFileName(name, lang string) string {
	plain := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(latin.Replace(name)))
	n := slug(plain, 40)
	if strings.ContainsFunc(plain, func(r rune) bool {
		return r > unicode.MaxLatin1 && unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r)
	}) {
		r := []rune(strings.Join(strings.FieldsFunc(strings.ToLower(norm.NFC.String(name)), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
		}), "-"))
		n = strings.Trim(string(r[:min(len(r), 40)]), "-")
	}
	return n + "-cv-" + lang + ".pdf"
}

// CheckATS renders the PDF and re-reads it like an ATS parser.
func (e *Engine) CheckATS(ctx context.Context, jobID int64) (ATSReport, error) {
	pdf, cv, a, err := e.RenderPDF(ctx, jobID)
	if err != nil {
		return ATSReport{}, err
	}
	p, j, _, err := e.load(ctx, jobID)
	if err != nil {
		return ATSReport{}, err
	}
	// Key skills: the emphasised ones plus the posting's required skills the CV shows.
	var key []string
	skillName := map[string]string{}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			skillName[s.ID] = profile.Pick(a.Lang, s.Name, s.NameEN, s.NameTR)
		}
	}
	for _, id := range a.Selection.Skills {
		if n := skillName[id]; n != "" {
			key = append(key, n)
		}
	}
	text := CVText(cv)
	for _, k := range Keywords(p, j, text) {
		// The CV may show it under another name: "İngilizce" for "English".
		if k.Required && k.Status == KWShown && strings.Contains(squash(text), squash(k.Term)) {
			key = append(key, k.Term)
		}
	}
	return CheckPDF(ctx, pdf, cv, dedupe(key))
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		k := textnorm.Fold(s)
		if !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	return out
}

// untranslated counts the profile labels that have no variant in lang and are
// not technology names (those read the same in every language).
func untranslated(p *profile.Profile, lang string) int {
	return countUntranslated(p, lang, func(profile.Label) bool { return true })
}

// toTranslate is untranslated without the labels that already are in lang: a
// profile written in the language of the package has nothing to translate.
// In an English profile only labels with Turkish letters count (names of
// schools and companies keep them).
func toTranslate(p *profile.Profile, lang string) int {
	own := profileLang(p) == lang
	return countUntranslated(p, lang, func(l profile.Label) bool {
		return !own ||
			lang == "en" && l.Kind != "Okul" && l.Kind != "Şirket" && strings.ContainsAny(l.Base, "ığşçöüİĞŞÇÖÜ")
	})
}

// profileLang guesses the language the facts are written in ("other": too
// little text to tell).
func profileLang(p *profile.Profile) string {
	var sb strings.Builder
	sb.WriteString(p.Basics.Summary)
	for _, e := range p.Experience {
		for _, b := range e.Bullets {
			sb.WriteString(" " + b.Text)
		}
	}
	for _, e := range p.Projects {
		for _, b := range e.Bullets {
			sb.WriteString(" " + b.Text)
		}
	}
	return contract.DetectLanguage(sb.String())
}

func countUntranslated(p *profile.Profile, lang string, want func(profile.Label) bool) int {
	n := 0
	for _, l := range profile.MissingLabels(p, lang) {
		if l.Kind == "Beceri" && IsBuiltinTech(l.Base) {
			continue
		}
		if l.Kind == "Derece" && lang == "en" && degreeLabel(l.Base, "en") != l.Base {
			continue // translated by the built-in mapping
		}
		if want(l) {
			n++
		}
	}
	return n
}
