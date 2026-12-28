package profile

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// linkKey is what two spellings of one address share: a CV prints it without "https://www."
// and the last slash, and with its letters readable (see apply.contactLine).
func linkKey(u string) string {
	if d, err := url.PathUnescape(u); err == nil {
		u = d
	}
	u = strings.ToLower(strings.TrimSpace(u))
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	if host, page, ok := strings.Cut(u, "linkedin.com/"); ok && !strings.Contains(host, "/") { // "tr.linkedin.com/in/ada?originalSubdomain=tr"
		page, _, _ = strings.Cut(page, "?")
		u = "linkedin.com/" + page
	}
	return strings.TrimSuffix(strings.TrimPrefix(u, "www."), "/")
}

// StillFits leaves out the accepted changes the profile has outgrown since they were
// proposed: a review may stay open while the user types. What the user wrote
// meanwhile wins, an entry they added is not added twice, and one they deleted does
// not stop the others. An entry marked as a duplicate was ticked on purpose.
func StillFits(p *Profile, accepted []ImportChange) []ImportChange {
	return slices.DeleteFunc(slices.Clone(accepted), func(c ImportChange) bool { return !c.Duplicate && outgrown(p, c) })
}

func outgrown(p *Profile, c ImportChange) bool {
	same := func(a, b string) bool { return textnorm.Key(a) == textnorm.Key(b) }
	start := func(a, b string) bool { // "2020" and "2020-05"
		n := min(len(a), len(b))
		return a[:n] == b[:n]
	}
	read := func(v any) bool { return json.Unmarshal([]byte(c.Payload), v) == nil } // else ApplyImport tells
	if c.Op == OpFill && (c.Section == "experience" || c.Section == "education") {
		var v itemEnd
		if !read(&v) {
			return false
		}
		open := slices.ContainsFunc(p.Experience, func(e Experience) bool { return e.ID == v.ItemID && e.End == "" })
		if c.Section == "education" {
			open = slices.ContainsFunc(p.Education, func(e Education) bool { return e.ID == v.ItemID && e.End == "" })
		}
		return !open
	}
	switch c.Section {
	case "basics":
		var v struct {
			Field string `json:"field"`
			Link  *Link  `json:"link"`
		}
		if !read(&v) {
			return false
		}
		if v.Link != nil {
			return slices.ContainsFunc(p.Basics.Links, func(l Link) bool { return linkKey(l.URL) == linkKey(v.Link.URL) })
		}
		b := p.Basics
		now, known := map[string]string{"name": b.Name, "email": b.Email, "phone": b.Phone, "city": b.City, "summary": b.Summary, "military_status": b.MilitaryStatus}[v.Field]
		return known && strings.TrimSpace(now) != strings.TrimSpace(c.Old)
	case "education":
		var v Education
		return read(&v) && slices.ContainsFunc(p.Education, func(e Education) bool {
			return same(e.School, v.School) && same(e.Field, v.Field) && start(e.Start, v.Start) && !otherDegree(e, v)
		})
	case "experience":
		var v Experience
		return read(&v) && slices.ContainsFunc(p.Experience, func(e Experience) bool {
			return same(e.Company, v.Company) && same(e.Role, v.Role) && start(e.Start, v.Start)
		})
	case "projects":
		var v Project
		return read(&v) && slices.ContainsFunc(p.Projects, func(e Project) bool { return same(e.Name, v.Name) })
	case "languages":
		var v Language
		return read(&v) && slices.ContainsFunc(p.Languages, func(e Language) bool { return same(e.Language, v.Language) })
	case "certifications":
		var v Certification
		return read(&v) && slices.ContainsFunc(p.Certifications, func(e Certification) bool { return same(e.Name, v.Name) && start(e.Date, v.Date) })
	case "licences":
		var v Licence
		return read(&v) && slices.ContainsFunc(p.Licences, func(e Licence) bool { return same(e.Name, v.Name) && same(e.Class, v.Class) })
	case "skills":
		var v struct {
			Skill Skill `json:"skill"`
		}
		return read(&v) && slices.ContainsFunc(p.Skills, func(g SkillGroup) bool {
			return slices.ContainsFunc(g.Items, func(s Skill) bool { return strings.EqualFold(s.Name, v.Skill.Name) })
		})
	case "bullet":
		var v struct {
			Section string `json:"section"`
			ItemID  string `json:"itemId"`
			Bullet  Bullet `json:"bullet"`
		}
		if !read(&v) {
			return false
		}
		of := func(id string, bs []Bullet) bool {
			return id == v.ItemID && !slices.ContainsFunc(bs, func(b Bullet) bool { return same(b.Text, v.Bullet.Text) })
		}
		if v.Section == "projects" {
			return !slices.ContainsFunc(p.Projects, func(e Project) bool { return of(e.ID, e.Bullets) })
		}
		return !slices.ContainsFunc(p.Experience, func(e Experience) bool { return of(e.ID, e.Bullets) })
	}
	return false
}
