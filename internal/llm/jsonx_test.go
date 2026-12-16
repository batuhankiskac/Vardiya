package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExtractJSON(t *testing.T) {
	cases := []struct {
		name, in string
		ok       bool
		want     string
	}{
		{"bare", `{"a":1}`, true, `{"a":1}`},
		{"fenced", "Here you go:\n```json\n{\"a\": 1, \"b\": [1,2]}\n```\nbye", true, `{"a":1,"b":[1,2]}`},
		{"prose around", `Sure! {"a":"x } y"} hope it helps`, true, `{"a":"x } y"}`},
		{"trailing comma", `{"a":1,"b":[1,2,],}`, true, `{"a":1,"b":[1,2]}`},
		{"second object ignored", `{"a":1} {"b":2}`, true, `{"a":1}`},
		{"nested braces in prose first", `Use {braces} like so: {"a":2}`, true, `{"a":2}`},
		{"none", `no json here`, false, ""},
		{"empty", ``, false, ""},
		{"truncated", `{"a":`, false, ""},
	}
	for _, c := range cases {
		got, err := ExtractJSON(c.in)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
			continue
		}
		if c.ok && string(got) != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

const testSchema = `{"type":"object","required":["name","kind","tags"],"properties":{
 "name":{"type":"string"},
 "kind":{"enum":["a","b"]},
 "n":{"type":["integer","null"]},
 "tags":{"type":"array","items":{"type":"string"}}}}`

func TestValidateSchema(t *testing.T) {
	good := `{"name":"x","kind":"a","n":null,"tags":["t"]}`
	if err := ValidateSchema(json.RawMessage(testSchema), json.RawMessage(good)); err != nil {
		t.Fatalf("good doc rejected: %v", err)
	}
	bad := map[string]string{
		`{"kind":"a","tags":[]}`:                    "missing required",
		`{"name":"x","kind":"c","tags":[]}`:         "not one of",
		`{"name":"x","kind":"a","tags":[1]}`:        "expected string",
		`{"name":"x","kind":"a","n":1.5,"tags":[]}`: "expected integer",
		`{"name":5,"kind":"a","tags":[]}`:           "expected string",
		`{"name":"x","kind":"a","tags":"nope"}`:     "expected array",
	}
	for doc, want := range bad {
		err := ValidateSchema(json.RawMessage(testSchema), json.RawMessage(doc))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("doc %s: err = %v, want containing %q", doc, err, want)
		}
	}
}

func TestCacheKey(t *testing.T) {
	a := CacheKey("extract", "v1", "p1", "m", []byte("x"))
	if len(a) != 64 {
		t.Fatalf("len = %d", len(a))
	}
	for name, other := range map[string]string{
		"task":    CacheKey("other", "v1", "p1", "m", []byte("x")),
		"version": CacheKey("extract", "v2", "p1", "m", []byte("x")),
		"prov":    CacheKey("extract", "v1", "p2", "m", []byte("x")),
		"model":   CacheKey("extract", "v1", "p1", "n", []byte("x")),
		"input":   CacheKey("extract", "v1", "p1", "m", []byte("y")),
	} {
		if other == a {
			t.Errorf("changing %s must change the key", name)
		}
	}
	if a != CacheKey("extract", "v1", "p1", "m", []byte("x")) {
		t.Error("key is not deterministic")
	}
}
