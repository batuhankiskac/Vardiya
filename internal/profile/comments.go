package profile

import (
	"bytes"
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
	var dst, src yaml.Node
	if yaml.Unmarshal([]byte(old), &src) != nil || yaml.Unmarshal([]byte(text), &dst) != nil || len(dst.Content) == 0 {
		return text
	}
	var lost []string
	moveComments(&dst, &src, &lost)
	end := ""
	if len(lost) > 0 {
		end = "\n" + strings.Join(lost, "\n") + "\n"
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if enc.Encode(&dst) == nil && enc.Close() == nil && sameValues(buf.String()+end, text) {
		return buf.String() + end
	}
	// The library moved something: then all of them stand at the end.
	lost = nil
	allComments(&src, &lost)
	if with := text + "\n" + strings.Join(lost, "\n") + "\n"; len(lost) > 0 && sameValues(with, text) {
		return with
	}
	return text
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
		at := map[string]*yaml.Node{}
		for i, n := range dst.Content {
			at[entryName(n, i)] = n
		}
		for i, n := range src.Content {
			name := entryName(n, i)
			to := at[name]
			if to == nil && strings.HasPrefix(name, "#") && i < len(dst.Content) && len(src.Content) == len(dst.Content) {
				to = dst.Content[i] // the app gave it an ID since
			}
			if to == nil {
				allComments(n, lost)
				continue
			}
			moveComments(to, n, lost)
			delete(at, name)
		}
	}
}

// entryName tells the entries of a list apart: the ID, else the value, else the place.
func entryName(n *yaml.Node, i int) string {
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	if k := keyAt(n, "id"); n.Kind == yaml.MappingNode && k >= 0 {
		return "id " + n.Content[k+1].Value
	}
	return "#" + strconv.Itoa(i)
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
