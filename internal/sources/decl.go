package sources

// Declarative sources: a YAML file describes one JSON or RSS/Atom job feed and
// how its items map onto RawJob, so a new source needs no Go code. This file
// holds the schema, parsing and validation; decl_fetch.go runs a definition
// and decl_load.go finds definitions (embedded + user folder).
//
// Safety model: definitions are data, never code. Only GET, only http(s),
// no credentials or cookies, no templates beyond the {page} and {query}
// placeholders, and hard caps on pages, items, body size and file size. All
// HTTP goes through the collector's Doer (rate limit + User-Agent).

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/yamlone"
	"gopkg.in/yaml.v3"
)

// Limits of one declarative source.
const (
	DeclMaxFileBytes = 64 << 10 // largest accepted definition file
	DeclMaxPages     = 10       // paging cap per query
	DeclMaxQueries   = 8        // sub-requests per fetch
	DeclMaxItems     = 2000     // postings kept per fetch
	DeclMaxBody      = 8 << 20  // response body cap per request
)

// Def is one parsed declarative source definition.
type Def struct {
	ID          string `yaml:"id"`          // [a-z0-9-], 2-40 chars; the ATS id becomes "x-<id>"
	Name        string `yaml:"name"`        // display name
	Homepage    string `yaml:"homepage"`    // http(s) site of the source
	Description string `yaml:"description"` // one line shown under the name
	Pack        string `yaml:"pack"`        // "", "tech" or "public"
	Kind        string `yaml:"kind"`        // "json" or "rss"

	Request  DefRequest `yaml:"request"`
	Items    string     `yaml:"items"` // json: path to the array of postings ("" = root array); ignored for rss
	Fields   DefFields  `yaml:"fields"`
	Defaults DefDefault `yaml:"defaults"`

	// Queries and Keywords are the initial values of the source's search
	// phrases / keyword filter; the user can change them on the Sources screen.
	Queries  []string `yaml:"queries"`
	Keywords []string `yaml:"keywords"`
}

// DefRequest describes the HTTP request.
type DefRequest struct {
	URL      string            `yaml:"url"`    // may contain {page} and {query}
	Method   string            `yaml:"method"` // only "GET" (default)
	Headers  map[string]string `yaml:"headers"`
	MaxPages int               `yaml:"max_pages"` // pages per query when url has {page} (default 1)
	// FirstPage is the value {page} starts at (default 1; some APIs start at 0).
	FirstPage *int `yaml:"first_page"`
	// PageSize stops paging early when a page holds fewer items than this.
	PageSize int `yaml:"page_size"`
}

// Paths is a field mapping: one path, or a list whose values are joined.
type Paths []string

// UnmarshalYAML accepts a scalar or a sequence of scalars.
func (p *Paths) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Value != "" {
			*p = Paths{n.Value}
		}
		return nil
	case yaml.SequenceNode:
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				return fmt.Errorf(i18n.L("sources.decl.fieldMappingShape"), c.Line)
			}
			*p = append(*p, c.Value)
		}
		return nil
	}
	return fmt.Errorf(i18n.L("sources.decl.fieldMappingShape"), n.Line)
}

// DefFields maps RawJob fields to paths in an item. For json a path is a dot
// path ("job.title", "locations.0.name", "tags" for an array of strings); for
// rss it is a child element name ("title", "pubDate", "link@href").
type DefFields struct {
	ID         Paths `yaml:"id"`         // stable posting id; defaults to the URL
	Title      Paths `yaml:"title"`      // required
	URL        Paths `yaml:"url"`        // required; relative values are resolved against request.url
	Company    Paths `yaml:"company"`    // employer; falls back to defaults.company, then the source name
	Location   Paths `yaml:"location"`   //
	Department Paths `yaml:"department"` // team or category
	Desc       Paths `yaml:"description"`
	Posted     Paths `yaml:"posted"`     // date string, or epoch seconds / milliseconds
	Deadline   Paths `yaml:"deadline"`   //
	Remote     Paths `yaml:"remote"`     // bool, or text containing remote/hybrid/onsite
	Employment Paths `yaml:"employment"` // text such as "Full-Time", "contract", "intern"
	Salary     Paths `yaml:"salary"`     //
	Tags       Paths `yaml:"tags"`       // searched by keyword filters, never stored
	// PostedFormat is an optional Go time layout for posted/deadline strings
	// the built-in formats do not cover (e.g. "02.01.2006").
	PostedFormat string `yaml:"posted_format"`
}

// DefDefault holds constants used when a field is not mapped or empty.
type DefDefault struct {
	Company    string `yaml:"company"`
	Remote     string `yaml:"remote"`     // remote | hybrid | onsite
	Employment string `yaml:"employment"` // free text, like fields.employment
}

var (
	reDeclID     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)
	reHeaderName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,39}$`)
	// Headers a definition must not set: credentials and hop-by-hop/identity
	// headers the collector owns.
	forbiddenHeaders = map[string]bool{
		"authorization": true, "proxy-authorization": true, "cookie": true, "set-cookie": true,
		"host": true, "user-agent": true, "content-length": true, "connection": true,
		"x-api-key": true, "api-key": true, "x-auth-token": true,
	}
)

// ParseDef parses and validates one definition document. Unknown keys are
// errors so typos do not silently do nothing.
func ParseDef(b []byte) (*Def, error) {
	if len(b) > DeclMaxFileBytes {
		return nil, i18n.Errorf("sources.decl.fileTooLarge", DeclMaxFileBytes>>10)
	}
	var d Def
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf(i18n.L("sources.decl.invalidYaml"), err)
	}
	if line, err := yamlone.Second(dec); err != nil {
		return nil, fmt.Errorf(i18n.L("sources.decl.invalidYaml"), err)
	} else if line > 0 {
		return nil, i18n.Errorf("sources.decl.second", line)
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return &d, nil
}

// Validate checks the definition and normalizes defaults in place.
func (d *Def) Validate() error {
	d.ID = strings.TrimSpace(d.ID)
	d.Name = strings.TrimSpace(d.Name)
	d.Kind = strings.ToLower(strings.TrimSpace(d.Kind))
	d.Pack = strings.ToLower(strings.TrimSpace(d.Pack))
	if !reDeclID.MatchString(d.ID) {
		return i18n.Errorf("sources.decl.badId", d.ID)
	}
	if d.Name == "" {
		return i18n.Errorf("sources.decl.nameRequired")
	}
	if d.Pack != "" && d.Pack != model.PackTech && d.Pack != model.PackPublic {
		return i18n.Errorf("sources.decl.badPack", d.Pack, model.PackTech, model.PackPublic)
	}
	if d.Homepage != "" {
		if err := checkHTTPURL(d.Homepage); err != nil {
			return fmt.Errorf(i18n.L("sources.decl.homepage"), err)
		}
	}
	switch d.Kind {
	case "json", "rss":
	case "html":
		return i18n.Errorf("sources.decl.htmlKind")
	default:
		return i18n.Errorf("sources.decl.badKind", d.Kind)
	}
	r := &d.Request
	if r.Method == "" {
		r.Method = "GET"
	}
	if !strings.EqualFold(r.Method, "GET") {
		return i18n.Errorf("sources.decl.onlyGet")
	}
	r.Method = "GET"
	if strings.TrimSpace(r.URL) == "" {
		return i18n.Errorf("sources.decl.urlRequired")
	}
	if err := checkHTTPURL(expandURL(r.URL, 1, "x")); err != nil {
		return fmt.Errorf(i18n.L("sources.decl.requestUrl"), err)
	}
	for k, v := range r.Headers {
		if !reHeaderName.MatchString(k) {
			return i18n.Errorf("sources.decl.badHeaderName", k)
		}
		if forbiddenHeaders[strings.ToLower(k)] {
			return i18n.Errorf("sources.decl.headerNotAllowed", k)
		}
		if strings.ContainsAny(v, "\r\n") || len(v) > 300 {
			return i18n.Errorf("sources.decl.badHeaderValue", k)
		}
	}
	if r.MaxPages < 0 || r.MaxPages > DeclMaxPages {
		return i18n.Errorf("sources.decl.maxPagesRange", DeclMaxPages)
	}
	if r.MaxPages == 0 {
		r.MaxPages = 1
	}
	if r.MaxPages > 1 && !strings.Contains(r.URL, "{page}") {
		return i18n.Errorf("sources.decl.maxPagesNeedsPage")
	}
	if r.FirstPage != nil && (*r.FirstPage < 0 || *r.FirstPage > 1000) {
		return i18n.Errorf("sources.decl.firstPageRange")
	}
	if r.PageSize < 0 {
		return i18n.Errorf("sources.decl.pageSizeNegative")
	}
	if len(d.Fields.Title) == 0 {
		return i18n.Errorf("sources.decl.titleRequired")
	}
	if len(d.Fields.URL) == 0 {
		return i18n.Errorf("sources.decl.fieldUrlRequired")
	}
	if len(d.Queries) > DeclMaxQueries {
		return i18n.Errorf("sources.decl.tooManyQueries", DeclMaxQueries)
	}
	if v := strings.ToLower(strings.TrimSpace(d.Defaults.Remote)); v != "" {
		if remoteFromText(v) == model.RemoteUnknown {
			return i18n.Errorf("sources.decl.badRemote", d.Defaults.Remote)
		}
	}
	return nil
}

// checkHTTPURL requires an absolute http(s) URL without embedded credentials.
func checkHTTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return i18n.Errorf("sources.decl.notValidUrl")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return i18n.Errorf("sources.decl.onlyHttp")
	}
	if u.Host == "" {
		return i18n.Errorf("sources.decl.noHost")
	}
	if u.User != nil {
		return i18n.Errorf("sources.decl.urlCredentials")
	}
	return nil
}

// expandURL fills the two placeholders; query is URL-escaped.
func expandURL(tpl string, page int, query string) string {
	tpl = strings.ReplaceAll(tpl, "{page}", fmt.Sprint(page))
	return strings.ReplaceAll(tpl, "{query}", url.QueryEscape(query))
}

// ATSID is the ATS id and company slug of the source.
func (d *Def) ATSID() model.ATS { return model.ATS(model.DeclPrefix + d.ID) }

// Company returns the company entry that represents the source in the store.
func (d *Def) Company() model.Company {
	return model.Company{
		Slug: model.DeclPrefix + d.ID, Name: d.Name, ATS: d.ATSID(), Board: d.ID,
		Website: d.Homepage, Note: d.Description, Pack: d.Pack,
		Countries: []string{}, Keywords: append([]string{}, d.Keywords...), Queries: append([]string{}, d.Queries...),
	}
}
