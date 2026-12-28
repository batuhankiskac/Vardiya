package sources

import "testing"

func r85bDef(id string) string {
	return "id: " + id + "\nname: Source " + id + "\nhomepage: https://example.com\nkind: json\nrequest:\n  url: https://example.com/" + id + ".json\nitems: jobs\nfields:\n  id: id\n  title: title\n  url: url\n"
}

// Two sources in one file: the second never appears, and nothing says why.
func TestBughuntR85BSecondDefinition(t *testing.T) {
	if d, err := ParseDef([]byte(r85bDef("one") + "---\n" + r85bDef("two"))); err == nil {
		t.Errorf("only %q is read, the source below --- is dropped without an error", d.ID)
	}
	for name, text := range map[string]string{"plain": r85bDef("one"), "leading ---": "---\n" + r85bDef("one"), "closing ---": r85bDef("one") + "---\n"} {
		if _, err := ParseDef([]byte(text)); err != nil {
			t.Errorf("control %s: %v", name, err)
		}
	}
}
