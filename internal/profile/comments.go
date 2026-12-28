package profile

import (
	"bytes"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// keepComments returns the YAML text with the comments of old, the file as the user wrote
// it. A comment goes where its key or list entry is now; one whose place is gone moves to
// the end. The values are always those of text.
func keepComments(text, old string) string {
	if !strings.Contains(old, "#") {
		return text
	}
	// The library moves some comments a little each time. The text goes round until it stays,
	// or what the raw tab shows would differ from the file without an edit.
	with := putComments(text, old)
	for range 4 {
		next := putComments(text, with)
		if next == with {
			break
		}
		with = next
	}
	return with
}

func putComments(text, old string) string {
	var dst, src yaml.Node
	if yaml.Unmarshal([]byte(old), &src) != nil || yaml.Unmarshal([]byte(text), &dst) != nil || len(dst.Content) == 0 {
		return text
	}
	// Entries written without an ID have one now, given in the order of the file.
	if p, err := Parse(old); err == nil {
		var same yaml.Node
		if t, err := Marshal(p); err == nil && yaml.Unmarshal([]byte(t), &same) == nil {
			giveIDs(&src, &same)
		}
	}
	var lost []string
	moveComments(&dst, &src, &lost)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if enc.Encode(&dst) == nil && enc.Close() == nil {
		// What the library did not write goes to the end as well.
		var out yaml.Node
		if yaml.Unmarshal(buf.Bytes(), &out) == nil {
			lost = missing(&src, &out)
		}
		with := buf.String()
		if len(lost) > 0 {
			with += "\n" + strings.Join(lost, "\n") + "\n"
		}
		if sameValues(with, text) {
			return with
		}
	}
	// The library moved something: then all of them stand at the end.
	lost = nil
	allComments(&src, &lost)
	if with := text + "\n" + strings.Join(lost, "\n") + "\n"; len(lost) > 0 && sameValues(with, text) {
		return with
	}
	return text
}

// missing returns the comment lines of src that out has not, or not as often.
func missing(src, out *yaml.Node) []string {
	var want, have []string
	allComments(src, &want)
	allComments(out, &have)
	n := map[string]int{}
	for _, l := range strings.Split(strings.Join(have, "\n"), "\n") {
		n[strings.TrimSpace(l)]++
	}
	var lost []string
	for _, l := range strings.Split(strings.Join(want, "\n"), "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if n[l]--; n[l] < 0 {
			lost = append(lost, l)
		}
	}
	return lost
}

// giveIDs puts the IDs of same, src as the app reads it, into src.
func giveIDs(src, same *yaml.Node) {
	if src.Kind != same.Kind {
		return
	}
	switch src.Kind {
	case yaml.DocumentNode:
		if len(src.Content) > 0 && len(same.Content) > 0 {
			giveIDs(src.Content[0], same.Content[0])
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(src.Content); i += 2 {
			if k := keyAt(same, src.Content[i].Value); k >= 0 {
				giveIDs(src.Content[i+1], same.Content[k+1])
			}
		}
	case yaml.SequenceNode:
		if len(src.Content) != len(same.Content) {
			return // an empty entry was left out
		}
		for i, n := range src.Content {
			id := keyAt(same.Content[i], "id")
			if n.Kind == yaml.MappingNode && id >= 0 {
				if k := keyAt(n, "id"); k >= 0 {
					n.Content[k+1].Value = same.Content[i].Content[id+1].Value
				} else {
					n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "id"}, &yaml.Node{Kind: yaml.ScalarNode, Value: same.Content[i].Content[id+1].Value})
				}
			}
			giveIDs(n, same.Content[i])
		}
	}
}

func sameValues(a, b string) bool {
	p, err := Parse(a)
	q, err2 := Parse(b)
	if err != nil || err2 != nil {
		return false
	}
	x, err := Marshal(p)
	y, err2 := Marshal(q)
	return err == nil && err2 == nil && x == y
}

func moveComments(dst, src *yaml.Node, lost *[]string) {
	dst.HeadComment, dst.LineComment, dst.FootComment = src.HeadComment, src.LineComment, src.FootComment
	if src.LineComment != "" && src.Kind != yaml.ScalarNode {
		// Behind a list in one line; the app writes it in several, and there it has no place.
		dst.LineComment = ""
		dst.HeadComment = strings.TrimPrefix(dst.HeadComment+"\n"+src.LineComment, "\n")
	}
	if dst.Kind != src.Kind {
		for _, c := range src.Content {
			allComments(c, lost)
		}
		return
	}
	switch src.Kind {
	case yaml.DocumentNode:
		if len(src.Content) > 0 {
			moveComments(dst.Content[0], src.Content[0], lost)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(src.Content); i += 2 {
			if k := keyAt(dst, src.Content[i].Value); k >= 0 {
				moveComments(dst.Content[k], src.Content[i], lost)
				moveComments(dst.Content[k+1], src.Content[i+1], lost)
			} else {
				allComments(src.Content[i], lost)
				allComments(src.Content[i+1], lost)
			}
		}
	case yaml.SequenceNode:
		to, from := entryNames(dst), entryNames(src)
		for i, n := range src.Content {
			k := slices.Index(to, from[i])
			if k < 0 && len(to) == len(from) && !strings.HasPrefix(from[i], "id ") && !slices.Contains(from, to[i]) && alike(dst.Content[i], n) {
				k = i // changed in place
			}
			if k < 0 {
				allComments(n, lost)
				continue
			}
			moveComments(dst.Content[k], n, lost)
		}
	}
}

// alike reports two entries without an ID that are one, edited: a name, label or address is
// the same, or a list shares a value. A plain value has nothing that could tell.
func alike(a, b *yaml.Node) bool {
	for i := 0; a.Kind == yaml.MappingNode && i+1 < len(a.Content); i += 2 {
		k := keyAt(b, a.Content[i].Value)
		if k < 0 {
			continue
		}
		x, y := a.Content[i+1], b.Content[k+1]
		switch a.Content[i].Value {
		case "name", "label", "url":
			if x.Value != "" && x.Value == y.Value {
				return true
			}
		default:
			for _, v := range x.Content {
				if v.Value != "" && slices.ContainsFunc(y.Content, func(w *yaml.Node) bool { return w.Value == v.Value }) {
					return true
				}
			}
		}
	}
	return false
}

// entryNames tells the entries of a list apart: by ID, else address or name, else the
// value. A name that is there again gets its number.
func entryNames(list *yaml.Node) []string {
	names, n := []string{}, map[string]int{}
	for _, e := range list.Content {
		name := "value " + e.Value
		for _, key := range []string{"name", "url", "id"} {
			if k := keyAt(e, key); k >= 0 && e.Content[k+1].Value != "" {
				name = key + " " + e.Content[k+1].Value
			}
		}
		if n[name]++; n[name] > 1 {
			name += " #" + strconv.Itoa(n[name])
		}
		names = append(names, name)
	}
	return names
}

func keyAt(m *yaml.Node, key string) int {
	for i := 0; m.Kind == yaml.MappingNode && i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func allComments(n *yaml.Node, out *[]string) {
	for _, c := range []string{n.HeadComment, n.LineComment} {
		if c != "" {
			*out = append(*out, c)
		}
	}
	for _, c := range n.Content {
		allComments(c, out)
	}
	if n.FootComment != "" {
		*out = append(*out, n.FootComment)
	}
}
