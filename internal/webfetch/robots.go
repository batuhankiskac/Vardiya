package webfetch

import (
	"bufio"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// robotsRules holds the Allow/Disallow rules that apply to our user agent.
type robotsRules struct {
	rules []robotsRule
}

type robotsRule struct {
	allow   bool
	pattern string
}

// parseRobots extracts the rules of the group matching agent (a lowercase
// product token such as "vardiya"), falling back to the "*" group. Several
// groups of the same agent count as one (RFC 9309).
func parseRobots(body, agent string) robotsRules {
	type group struct {
		agents []string
		rules  []robotsRule
	}
	var groups []*group
	var cur *group
	lastWasAgent := false
	sc := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(body, "\ufeff")))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch k {
		case "user-agent":
			if cur == nil || !lastWasAgent {
				cur = &group{}
				groups = append(groups, cur)
			}
			cur.agents = append(cur.agents, strings.ToLower(v))
			lastWasAgent = true
		case "allow", "disallow":
			lastWasAgent = false
			if cur == nil {
				continue
			}
			if v == "" { // "Disallow:" with no value allows everything
				continue
			}
			cur.rules = append(cur.rules, robotsRule{allow: k == "allow", pattern: escapedPath(v)})
		default:
			lastWasAgent = false
		}
	}
	pick := func(match func(a string) bool) *group {
		var out *group
		for _, g := range groups {
			if slices.ContainsFunc(g.agents, match) {
				if out == nil {
					out = &group{}
				}
				out.rules = append(out.rules, g.rules...)
			}
		}
		return out
	}
	g := pick(func(a string) bool { return a != "*" && a != "" && strings.Contains(agent, a) })
	if g == nil {
		g = pick(func(a string) bool { return a == "*" })
	}
	if g == nil {
		return robotsRules{}
	}
	return robotsRules{rules: g.rules}
}

// allowed applies the longest-match rule (Allow wins ties) to a path+query.
func (r robotsRules) allowed(path string) bool {
	path = escapedPath(path)
	best, bestLen, allow := -1, -1, true
	for i, rule := range r.rules {
		if matchPattern(rule.pattern, path) {
			l := len(rule.pattern)
			if l > bestLen || (l == bestLen && rule.allow && !r.rules[best].allow) {
				best, bestLen = i, l
				allow = rule.allow
			}
		}
	}
	return allow
}

// escapedPath writes a path or rule the one way they can be compared: letters
// outside ASCII as %XX, the hex digits in upper case.
func escapedPath(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] >= 0x80:
			fmt.Fprintf(&b, "%%%02X", s[i])
		case s[i] == '%' && i+2 < len(s):
			b.WriteString(strings.ToUpper(s[i : i+3]))
			i += 2
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// matchPattern implements robots wildcards: '*' matches any run, a trailing
// '$' anchors the end; otherwise the pattern is a prefix.
func matchPattern(pat, s string) bool {
	anchored := strings.HasSuffix(pat, "$")
	pat = strings.TrimSuffix(pat, "$")
	parts := strings.Split(pat, "*")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	expr := "^" + strings.Join(parts, ".*")
	if anchored {
		expr += "$"
	}
	re, err := regexp.Compile(expr)
	return err == nil && re.MatchString(s)
}
