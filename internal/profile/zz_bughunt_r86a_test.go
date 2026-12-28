package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const r86head = "schema_version: 1\nbasics:\n  name: Elif Örnek\nlanguages:\n  - id: lang.en\n    language: English\n    level: B2\n"

func TestR86ADocumentEnds(t *testing.T) {
	for name, text := range map[string]string{
		"dots": r86head + "...\n", "dots and a comment": r86head + "...\n# end\n", "dots, dashes": r86head + "...\n---\n", "crlf": strings.ReplaceAll("---\n"+r86head+"---\n", "\n", "\r\n"),
		"comment first": "# mine\n---\n" + r86head, "directive": "%YAML 1.1\n---\n" + r86head, "bom": "\ufeff---\n" + r86head, "two empties": r86head + "---\n---\n# x\n---\n",
		"literal":         r86head + "summary_note: x\n",
		"dash in a block": strings.Replace(r86head, "  name: Elif Örnek\n", "  name: |-\n    Elif\n    ---\n    Örnek\n", 1),
	} {
		p, err := Parse(text)
		if name == "literal" {
			if err == nil {
				t.Error("control: unknown key")
			}
			continue
		}
		if err != nil || len(p.Languages) != 1 {
			t.Errorf("%s: %v %v", name, p, err)
		}
	}
	for _, v := range []string{"a\n---\nb", "---", "---\nb", "...\nb", "a\n...", "- x\n---\n", "  lead\n---\n", "\n---\nx", "--- a", "a\r\n---\r\nb", "a\n--- |\nb"} {
		p, err := Parse(r86head)
		if err != nil {
			t.Fatal(err)
		}
		p.Answers = append(p.Answers, Answer{Question: v, Answer: v})
		p.Basics.Name = v
		s, err := Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		q, err := Parse(s)
		if err != nil || q.Answers[0].Answer != p.Answers[0].Answer && strings.TrimSpace(q.Answers[0].Answer) != strings.TrimSpace(v) {
			t.Errorf("%q: %v\n%s", v, err, s)
		}
	}
}

// Notes below a last "---" are read as nothing, so the file loads; a save must keep them like any other comment.
func TestR86ANotesBelowTheLastLine(t *testing.T) {
	for name, sep := range map[string]string{"control: plain": "", "control: dots": "...\n", "dashes": "---\n"} {
		f := File{Path: filepath.Join(t.TempDir(), FileName)}
		if err := os.WriteFile(f.Path, []byte(r86head+sep+"# old summary: ten years in intensive care\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		p, err := f.Load()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		p.Basics.Name = "Elif Yeni"
		if _, err := f.Save(p); err != nil {
			t.Fatal(name, err)
		}
		b, _ := os.ReadFile(f.Path)
		if !strings.Contains(string(b), "# old summary: ten years") {
			t.Errorf("%s: the note is gone:\n%s", name, b)
		}
	}
}
