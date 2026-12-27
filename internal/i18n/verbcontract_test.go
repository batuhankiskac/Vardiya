package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestVerbContract checks the fmt-verb contract of every production call site
// of the i18n format functions (L, LN, T, TN, NewError, Errorf): the number of
// arguments fed to the message must equal the number of fmt verbs in the
// message table entry, otherwise fmt prints %!v(MISSING) or %!(EXTRA ...) at
// runtime. TestMessagesParity keeps the languages' verb lists equal, so
// checking the Turkish table covers every language; a translator changing the
// verbs in all languages at once is caught here.
//
// Two consumption paths are understood:
//   - inner: args passed to the i18n call itself, formatted by T's Sprintf;
//   - outer: the call sits in the format position of fmt.Errorf/Sprintf/
//     Appendf/Fprintf, whose remaining args consume the leftover verbs
//     (the eager fmt.Errorf(i18n.L("key"), err) pattern).
//
// Sites with a non-literal key or spread (args...) cannot be counted
// statically and are skipped; their number is logged so a mass skip is
// visible. A %w verb is only valid where fmt.Errorf consumes it: fed to the
// internal Sprintf or to fmt.Sprintf/Fprintf it would print %!w.
func TestVerbContract(t *testing.T) {
	root := findRepoRoot(t)
	fset := token.NewFileSet()
	st := &verbContractStats{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".claude", "frontend", "node_modules", "vendor", "testdata":
				if path != root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			t.Errorf("parse %s: %v", path, perr)
			return nil
		}
		checkVerbContractFile(t, fset, f, root, st)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	t.Logf("verb contract: %d sites checked, %d skipped (non-literal key), %d skipped (spread args)",
		st.checked, st.skippedDynamic, st.skippedSpread)
	if st.checked == 0 {
		t.Fatal("no i18n call sites found: the scan is broken, not the code")
	}
}

type verbContractStats struct {
	checked, skippedDynamic, skippedSpread int
}

// formatFunc describes one i18n format function: where the key argument sits,
// where the format args start, and whether the key selects a ".one"/".other"
// pair (LN/TN: n picks the form but is not itself a format arg).
type formatFunc struct {
	keyIdx, argStart int
	plural           bool
	errorRet         bool // NewError/Errorf: args resolve lazily in Error(), no outer consumer
}

var i18nFormatFuncs = map[string]formatFunc{
	"L":        {keyIdx: 0, argStart: 1},
	"LN":       {keyIdx: 0, argStart: 2, plural: true},
	"T":        {keyIdx: 1, argStart: 2},
	"TN":       {keyIdx: 1, argStart: 3, plural: true},
	"NewError": {keyIdx: 0, argStart: 1, errorRet: true},
	"Errorf":   {keyIdx: 0, argStart: 1, errorRet: true},
}

// fmtFormatPos maps an fmt format function to the position of its format
// argument and whether it supports the %w verb.
var fmtFormatPos = map[string]struct {
	pos       int
	supportsW bool
}{
	"Errorf":  {pos: 0, supportsW: true},
	"Sprintf": {pos: 0},
	"Appendf": {pos: 0},
	"Fprintf": {pos: 1},
}

func checkVerbContractFile(t *testing.T, fset *token.FileSet, f *ast.File, root string, st *verbContractStats) {
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || id.Name != "i18n" {
			return true
		}
		fn, ok := i18nFormatFuncs[sel.Sel.Name]
		if !ok {
			return true
		}
		checkVerbContractSite(t, fset, call, stack, root, fn, sel.Sel.Name, st)
		return true
	})
}

func checkVerbContractSite(t *testing.T, fset *token.FileSet, call *ast.CallExpr, stack []ast.Node, root string, fn formatFunc, name string, st *verbContractStats) {
	pos := fset.Position(call.Pos())
	where := strings.TrimPrefix(pos.Filename, root+string(filepath.Separator)) + ":" + strconv.Itoa(pos.Line)
	if len(call.Args) <= fn.keyIdx {
		return
	}
	keyExpr := unparen(call.Args[fn.keyIdx])
	lit, ok := keyExpr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		st.skippedDynamic++
		return
	}
	key, err := strconv.Unquote(lit.Value)
	if err != nil {
		st.skippedDynamic++
		return
	}
	if call.Ellipsis.IsValid() {
		st.skippedSpread++
		return
	}
	inner := len(call.Args) - fn.argStart
	if inner < 0 {
		return
	}
	// Outer consumer: the nearest enclosing call that takes this call as its
	// format argument.
	outer, outerSupportsW := 0, false
	if !fn.errorRet {
		if parent := enclosingCall(stack); parent != nil {
			if fs, ok := parent.Fun.(*ast.SelectorExpr); ok {
				if fid, ok := fs.X.(*ast.Ident); ok && fid.Name == "fmt" {
					if fp, ok := fmtFormatPos[fs.Sel.Name]; ok && fp.pos < len(parent.Args) && unparen(parent.Args[fp.pos]) == ast.Expr(call) {
						if parent.Ellipsis.IsValid() {
							st.skippedSpread++
							return
						}
						outer = len(parent.Args) - fp.pos - 1
						outerSupportsW = fp.supportsW
					}
				}
			}
		}
	}
	forms := []string{key}
	if fn.plural {
		forms = []string{key + ".one", key + ".other"}
	}
	for _, form := range forms {
		msg, ok := messages[TR][form]
		if !ok {
			t.Errorf("%s: i18n.%s(%q): key missing from the Turkish table (lookup would show the raw key)", where, name, form)
			continue
		}
		v := verbs(msg)
		if inner+outer != len(v) {
			t.Errorf("%s: i18n.%s(%q): %d format args (inner %d + outer %d) but the message has %d verbs %v",
				where, name, form, inner+outer, inner, outer, len(v), v)
			continue
		}
		// %w is only honoured by fmt.Errorf; anywhere else it prints %!w.
		if inner > 0 && inner <= len(v) {
			for _, verb := range v[:inner] {
				if verb == "%w" {
					t.Errorf("%s: i18n.%s(%q): %%w is fed to the internal Sprintf, which cannot wrap", where, name, form)
				}
			}
		}
		if outer > 0 && !outerSupportsW && inner <= len(v) {
			for _, verb := range v[inner:] {
				if verb == "%w" {
					t.Errorf("%s: i18n.%s(%q): %%w is fed to an fmt function that cannot wrap (only Errorf can)", where, name, form)
				}
			}
		}
	}
	st.checked++
}

// enclosingCall returns the nearest *ast.CallExpr below the top of stack (the
// node currently being visited).
func enclosingCall(stack []ast.Node) *ast.CallExpr {
	for i := len(stack) - 2; i >= 0; i-- {
		if c, ok := stack[i].(*ast.CallExpr); ok {
			return c
		}
	}
	return nil
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

// findRepoRoot walks up from the working directory (the package dir under go
// test) to the directory holding go.mod.
func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the working directory")
		}
		dir = parent
	}
}
