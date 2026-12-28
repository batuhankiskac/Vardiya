package profile

import "testing"

// Everything below a "---" is dropped without a word, and the next save removes it from
// the file. Parse refuses a misspelled key for that very reason.
func TestBughuntR85BSecondDocument(t *testing.T) {
	const head, tail = "schema_version: 1\nbasics:\n  name: Elif Örnek\n", "languages:\n  - id: lang.en\n    language: English\n    level: B2\n"
	p, err := Parse(head + "---\n" + tail)
	if err == nil && len(p.Languages) == 0 {
		t.Error("the languages below --- are gone and no error says so")
	}
	for name, text := range map[string]string{"plain": head + tail, "leading ---": "---\n" + head + tail, "closing ---": head + tail + "---\n", "closing ...": head + tail + "...\n", "comment after ---": head + tail + "---\n# end\n"} {
		if p, err := Parse(text); err != nil || len(p.Languages) != 1 {
			t.Errorf("control %s: %v, %v", name, p, err)
		}
	}
	if _, err := Parse(head + "langages: []\n"); err == nil {
		t.Error("control: a misspelled key is refused")
	}
}
