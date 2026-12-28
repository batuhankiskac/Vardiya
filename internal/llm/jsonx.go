package llm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	reFence         = regexp.MustCompile("(?s)```(?:json|JSON)?\\s*(.*?)```")
	reThink         = regexp.MustCompile(`(?s)^\s*<think>.*?</think>`)
	reTrailingComma = regexp.MustCompile(`,\s*([}\]])`)
)

// ExtractJSON pulls one JSON object (or array) out of model output: it
// accepts bare JSON, JSON inside ``` fences, or JSON surrounded by prose, and
// tolerates trailing commas. It returns the JSON bytes or an error.
func ExtractJSON(text string) (json.RawMessage, error) {
	// Reasoning in the reply may hold drafts of the answer.
	text = strings.TrimSpace(reThink.ReplaceAllString(text, ""))
	if text == "" {
		return nil, errors.New("empty response")
	}
	if strings.HasPrefix(text, "<think>") && !strings.Contains(text, "</think>") {
		return nil, errors.New("the response ends inside the reasoning")
	}
	// Some chat templates open the think block in the prompt.
	if i := strings.LastIndex(text, "</think>"); i >= 0 {
		if raw, err := ExtractJSON(text[i+len("</think>"):]); err == nil {
			return raw, nil
		}
	}
	var candidates []string
	candidates = append(candidates, text)
	for _, m := range reFence.FindAllStringSubmatch(text, -1) {
		candidates = append(candidates, strings.TrimSpace(m[1]))
	}
	candidates = append(candidates, balancedBlocks(text)...)
	for _, c := range candidates {
		if raw, ok := tryParse(c); ok {
			return raw, nil
		}
		if raw, ok := tryParse(reTrailingComma.ReplaceAllString(c, "$1")); ok {
			return raw, nil
		}
	}
	return nil, errors.New("no valid JSON found in response")
}

func tryParse(s string) (json.RawMessage, bool) {
	s = strings.TrimSpace(s)
	if s == "" || (s[0] != '{' && s[0] != '[') {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(s))
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	// Only the first value counts; prose after it is ignored. The original
	// bytes are kept (compacted) so key order survives.
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(s[:dec.InputOffset()])); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

// balancedBlocks returns every {...} block (outermost first for each start
// position), honouring string literals, so prose containing stray braces
// does not hide the real JSON object.
func balancedBlocks(s string) []string {
	var out []string
	for start := strings.IndexByte(s, '{'); start >= 0; {
		depth, inStr, esc := 0, false, false
		for i := start; i < len(s); i++ {
			c := s[i]
			switch {
			case inStr:
				switch {
				case esc:
					esc = false
				case c == '\\':
					esc = true
				case c == '"':
					inStr = false
				}
			case c == '"':
				inStr = true
			case c == '{':
				depth++
			case c == '}':
				depth--
			}
			if depth == 0 && !inStr && c == '}' {
				out = append(out, s[start:i+1])
				break
			}
		}
		next := strings.IndexByte(s[start+1:], '{')
		if next < 0 {
			break
		}
		start += 1 + next
	}
	return out
}

// reWhole matches a whole number written as "4.0", or a string to step over.
var reWhole = regexp.MustCompile(`"(?:\\.|[^"\\])*"|(-?\d+)\.0+\b`)

// plainIntegers writes "4.0" as "4": the same number, also an integer for JSON
// Schema, which Go does not read into an int.
func plainIntegers(raw json.RawMessage) json.RawMessage {
	if !bytes.Contains(raw, []byte(".0")) {
		return raw
	}
	return reWhole.ReplaceAllFunc(raw, func(m []byte) []byte {
		if m[0] == '"' {
			return m
		}
		return m[:bytes.IndexByte(m, '.')]
	})
}

// ValidateSchema checks doc against the small JSON Schema subset the app
// uses (type, properties, required, enum, items, nullable type arrays).
// Providers do not all enforce schemas (and enforcing ones still allow
// semantically empty values), so every structured response is checked here.
func ValidateSchema(schema, doc json.RawMessage) error {
	var s, d any
	if err := json.Unmarshal(schema, &s); err != nil {
		return fmt.Errorf("bad schema: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	if err := dec.Decode(&d); err != nil {
		return fmt.Errorf("bad JSON: %w", err)
	}
	return validate("$", s, d)
}

func validate(path string, schema, v any) error {
	sm, ok := schema.(map[string]any)
	if !ok {
		return nil
	}
	if types := schemaTypes(sm["type"]); len(types) > 0 {
		okType := false
		for _, t := range types {
			if typeMatches(t, v) {
				okType = true
				break
			}
		}
		if !okType {
			return fmt.Errorf("%s: expected %s, got %s", path, strings.Join(types, "|"), jsonTypeName(v))
		}
	}
	if enum, ok := sm["enum"].([]any); ok {
		found := false
		for _, e := range enum {
			if fmt.Sprint(e) == fmt.Sprint(v) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%s: %v is not one of %v", path, v, enum)
		}
	}
	switch val := v.(type) {
	case map[string]any:
		if req, ok := sm["required"].([]any); ok {
			for _, r := range req {
				if name, _ := r.(string); name != "" {
					if _, present := val[name]; !present {
						return fmt.Errorf("%s: missing required property %q", path, name)
					}
				}
			}
		}
		if props, ok := sm["properties"].(map[string]any); ok {
			for name, ps := range props {
				if pv, present := val[name]; present {
					if err := validate(path+"."+name, ps, pv); err != nil {
						return err
					}
				}
			}
		}
	case []any:
		if items, ok := sm["items"]; ok {
			for i, it := range val {
				if err := validate(fmt.Sprintf("%s[%d]", path, i), items, it); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func schemaTypes(t any) []string {
	switch x := t.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func typeMatches(t string, v any) bool {
	switch t {
	case "null":
		return v == nil
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "number":
		_, ok := v.(json.Number)
		return ok
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		_, err := n.Int64()
		return err == nil
	}
	return true
}

func jsonTypeName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case json.Number:
		return "number"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	}
	return "unknown"
}
