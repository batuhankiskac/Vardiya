// Package typst renders the application CV: a fixed one-column template
// (cv.typ) fed with JSON, compiled to PDF or PNG pages by the user's own
// `typst` binary.
//
// Invariants:
//   - The template is embedded and written to a private temp dir next to the
//     data file for every render; compilation is rooted in that dir, so the
//     template can only read data.json.
//   - System fonts are ignored (--ignore-system-fonts): the template asks for
//     "Libertinus Serif", a font every official typst build embeds, so the
//     output is the same on macOS and Windows. If the build lacks it, Render
//     fails loudly instead of silently substituting a different font.
//   - The binary is found on PATH first, then in the usual install
//     directories (a GUI app started from Finder or the Start menu does not
//     inherit the shell PATH), and last in the copy Install put in the app's
//     data directory.
package typst

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/procutil"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
)

//go:embed cv.typ
var templateSource []byte

// Font is the family the template requests.
const Font = "Libertinus Serif"

// InstallHint is the message shown when typst is not installed.
func InstallHint() string { return i18n.L("typst.installHint") }

// ErrNotFound is returned (wrapped with the install hint) when no binary exists.
var ErrNotFound = i18n.NewError("typst.typstNotFound")

// CV is the whole document handed to the template.
type CV struct {
	Lang     string    `json:"lang"`     // "en" | "tr"
	Template string    `json:"template"` // "classic" | "modern"
	Density  int       `json:"density"`  // -1 compact, 0 normal, 1 spacious
	FontSize float64   `json:"fontSize"`
	Name     string    `json:"name"`
	Contact  []Contact `json:"contact"`
	// Summary is an optional short profile paragraph printed under the
	// contact line without a heading (the user's own basics.summary).
	Summary  string    `json:"summary"`
	Sections []Section `json:"sections"`
}

// Contact is one item of the contact line; URL makes it a link.
type Contact struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// Section is one headed block: entries (education, experience ...), label
// lines (skills, languages) or free text.
type Section struct {
	Heading string  `json:"heading"`
	Entries []Entry `json:"entries"`
	Lines   []Line  `json:"lines"`
	Text    string  `json:"text"`
}

// Entry is one item with an optional bullet list.
type Entry struct {
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle"`
	Dates    string   `json:"dates"`
	Meta     string   `json:"meta"`
	Bullets  []string `json:"bullets"`
}

// Line is "Label: text".
type Line struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// Headings are the standard section titles per language. They are standard
// on purpose (ATS parsers look for them).
type Headings struct {
	Education, Experience, Projects, Skills, Languages, Certifications, Licences string
}

// HeadingsFor returns the headings of a language ("tr" or anything else = English).
func HeadingsFor(lang string) Headings {
	if lang == "tr" {
		return Headings{Education: "Eğitim", Experience: "Deneyim", Projects: "Projeler", Skills: "Beceriler",
			Languages: "Diller", Certifications: "Sertifikalar", Licences: "Ehliyet ve Lisanslar"}
	}
	return Headings{Education: "Education", Experience: "Experience", Projects: "Projects", Skills: "Skills",
		Languages: "Languages", Certifications: "Certifications", Licences: "Licences"}
}

// Binary is a located typst executable.
type Binary struct {
	Path    string
	Version string
}

// Find locates typst: the custom path when given, else PATH, else the usual
// install directories. The error is localised and carries the install hint.
func Find(custom string) (Binary, error) { return FindIn(custom, "") }

// FindIn is Find with the app-managed copy under dataDir (see Installer) as
// the last resort.
func FindIn(custom, dataDir string) (Binary, error) {
	if custom = strings.TrimSpace(custom); custom != "" {
		if st, err := os.Stat(custom); err != nil || st.IsDir() {
			return Binary{}, fmt.Errorf(i18n.L("typst.theGivenPathIsInvalid"), ErrNotFound, custom, InstallHint())
		}
		return probe(custom)
	}
	paths := candidates()
	if p, err := exec.LookPath("typst"); err == nil {
		paths = append([]string{p}, paths...)
	}
	if dataDir != "" {
		paths = append(paths, ManagedPath(dataDir))
		// The copy an older app version installed still makes PDFs.
		old, _ := filepath.Glob(filepath.Join(globEscape(dataDir), "tools", "typst-*", exeName()))
		slices.Reverse(old)
		paths = append(paths, old...)
	}
	var first error // a copy that does not run must not hide one that does
	for _, p := range paths {
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			continue
		}
		b, err := probe(p)
		if err == nil {
			return b, nil
		}
		if first == nil {
			first = err
		}
	}
	if first != nil {
		return Binary{}, first
	}
	return Binary{}, fmt.Errorf("%w. %s", ErrNotFound, InstallHint())
}

// globEscape keeps a folder name with "[" from being read as a pattern.
func globEscape(dir string) string {
	if runtime.GOOS == "windows" {
		return dir // no escaping there; "[" would only miss the old copy
	}
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "*", `\*`, "?", `\?`).Replace(dir)
}

func candidates() []string {
	exe := "typst"
	var dirs []string
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		exe = "typst.exe"
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			dirs = append(dirs, filepath.Join(v, "Microsoft", "WinGet", "Links"))
		}
		if v := os.Getenv("ProgramFiles"); v != "" {
			dirs = append(dirs, filepath.Join(v, "Typst"))
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".cargo", "bin"), filepath.Join(home, "scoop", "shims"))
		}
	} else {
		dirs = []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/snap/bin"}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".cargo", "bin"), filepath.Join(home, ".local", "bin"))
		}
	}
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, filepath.Join(d, exe))
	}
	return out
}

func probe(path string) (Binary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := procutil.Quiet(exec.CommandContext(ctx, path, "--version")).Output()
	if err != nil {
		return Binary{}, i18n.NewError("typst.couldNotRun", path, err)
	}
	return Binary{Path: path, Version: strings.TrimSpace(string(out))}, nil
}

// Templates.
const (
	TemplateClassic = "classic"
	TemplateModern  = "modern"
)

// NormTemplate maps anything unknown (or empty) to the classic template.
func NormTemplate(t string) string {
	if t == TemplateModern {
		return TemplateModern
	}
	return TemplateClassic
}

// Result is a rendered PDF.
type Result struct {
	PDF      []byte
	Pages    int
	FontSize float64 // the size the fit loop settled on
	Density  int     // the density the fit loop settled on
}

// fitStep is one font size / spacing combination of the fit loop.
type fitStep struct {
	size    float64
	density int
}

// fitSteps run from roomy to tight: the first one that fits one page wins,
// so a short CV is set large and airy instead of leaving half the page empty,
// and a long one is squeezed step by step.
var fitSteps = []fitStep{
	{11, 1}, {10.5, 1}, {11, 0}, {10.5, 0}, {10, 0}, {10, -1}, {9.5, -1}, {9, -1}, {8.5, -1},
}

// PageCounter counts the pages of a PDF (injected so this package does not
// depend on a PDF library; see apply.PDFPages).
type PageCounter func(pdf []byte) (int, error)

// Render compiles the CV to PDF. When cv.FontSize is 0 the font size and
// spacing density are chosen automatically: the roomiest combination that
// still fits one page (a student CV should). If even the tightest does not
// fit, it is returned with Pages > 1 so the caller can warn.
func (b Binary) Render(ctx context.Context, cv CV, pages PageCounter) (Result, error) {
	if cv.FontSize > 0 {
		pdf, err := b.compile(ctx, cv, "pdf")
		if err != nil {
			return Result{}, err
		}
		return Result{PDF: pdf[0], Pages: count(pages, pdf[0]), FontSize: cv.FontSize, Density: cv.Density}, nil
	}
	var last Result
	for _, st := range fitSteps {
		cv.FontSize, cv.Density = st.size, st.density
		out, err := b.compile(ctx, cv, "pdf")
		if err != nil {
			return Result{}, err
		}
		last = Result{PDF: out[0], Pages: count(pages, out[0]), FontSize: st.size, Density: st.density}
		if last.Pages <= 1 {
			return last, nil
		}
	}
	return last, nil
}

func count(pc PageCounter, pdf []byte) int {
	if pc == nil {
		return 0
	}
	n, err := pc(pdf)
	if err != nil {
		return 0
	}
	return n
}

// PNG renders page previews at the given resolution (110 ppi is crisp enough
// for a side panel). cv.FontSize 0 uses the fit loop's choice.
func (b Binary) PNG(ctx context.Context, cv CV, ppi int, pages PageCounter) ([][]byte, Result, error) {
	res, err := b.Render(ctx, cv, pages)
	if err != nil {
		return nil, res, err
	}
	cv.FontSize, cv.Density = res.FontSize, res.Density
	if ppi <= 0 {
		ppi = 110
	}
	imgs, err := b.compileOpts(ctx, cv, "png", ppi)
	return imgs, res, err
}

func (b Binary) compile(ctx context.Context, cv CV, format string) ([][]byte, error) {
	return b.compileOpts(ctx, cv, format, 0)
}

func (b Binary) compileOpts(ctx context.Context, cv CV, format string, ppi int) ([][]byte, error) {
	dir, err := os.MkdirTemp("", "vardiya-typst-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cv.Template = NormTemplate(cv.Template)
	data, err := json.Marshal(cv)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "data.json"), data, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "cv.typ"), templateSource, 0o600); err != nil {
		return nil, err
	}
	out := "out.pdf"
	args := []string{"compile", "--root", dir, "--ignore-system-fonts", "--diagnostic-format", "human"}
	if format == "png" {
		out = "page-{p}.png"
		args = append(args, "--format", "png", "--ppi", fmt.Sprint(ppi))
	}
	args = append(args, filepath.Join(dir, "cv.typ"), filepath.Join(dir, out))
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := procutil.Quiet(exec.CommandContext(ctx, b.Path, args...))
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, i18n.NewError("typst.typstCompilationFailed", clipErr(stderr.String(), err))
	}
	if strings.Contains(stderr.String(), "unknown font family") {
		return nil, i18n.NewError("typst.thisTypstBuildLacksThe", Font, InstallHint())
	}
	if format == "pdf" {
		pdf, err := os.ReadFile(filepath.Join(dir, "out.pdf"))
		if err != nil {
			return nil, err
		}
		return [][]byte{pdf}, nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "page-*.png"))
	sort.Slice(files, func(i, j int) bool { return pageNo(files[i]) < pageNo(files[j]) })
	var imgs [][]byte
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		imgs = append(imgs, b)
	}
	if len(imgs) == 0 {
		return nil, i18n.NewError("typst.typstProducedNoPages")
	}
	return imgs, nil
}

func pageNo(path string) int {
	base := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "page-"), ".png")
	n := 0
	fmt.Sscanf(base, "%d", &n)
	return n
}

func clipErr(s string, err error) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return err.Error()
	}
	if r := []rune(s); len(r) > 800 {
		s = string(r[:800]) + "…"
	}
	return s
}
