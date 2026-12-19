package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

const jsonDef = `
id: demo-json
name: Demo JSON
homepage: https://example.com
description: test source
kind: json
request:
  url: %s/api?page={page}&q={query}
  max_pages: 3
  page_size: 4
  headers:
    Accept-Language: tr
items: data.jobs
queries: [golang]
fields:
  id: id
  title: title
  url: link
  company: company.name
  location: locations.name
  posted: published
  remote: work_mode
  employment: type
  tags: labels
  description: body
  salary: pay
defaults:
  company: Fallback Co
`

func serve(t *testing.T, files map[string]string) (*httptest.Server, *[]*http.Request) {
	t.Helper()
	var seen []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r)
		name, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Error(err)
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func mustDef(t *testing.T, y string) *Def {
	t.Helper()
	d, err := ParseDef([]byte(y))
	if err != nil {
		t.Fatalf("ParseDef: %v", err)
	}
	return d
}

func TestDeclJSON(t *testing.T) {
	srv, seen := serve(t, map[string]string{"/api": "decl_json.json"})
	d := mustDef(t, strings.Replace(jsonDef, "%s", srv.URL, 1))
	if d.ATSID() != "x-demo-json" || d.ATSID().Kind() != model.KindAggregator || !d.ATSID().IsFeed() {
		t.Fatalf("ats id/kind: %v %v", d.ATSID(), d.ATSID().Kind())
	}
	res, err := (&Declarative{Def: d}).Fetch(context.Background(), http.DefaultClient, Request{Company: d.Company()})
	if err != nil {
		t.Fatal(err)
	}
	// Page 1 has 4 items (< page_size is false), page 2 repeats them: added==0 stops paging.
	if len(*seen) != 2 {
		t.Fatalf("requests = %d, want 2", len(*seen))
	}
	if q := (*seen)[0].URL.Query(); q.Get("page") != "1" || q.Get("q") != "golang" || (*seen)[0].Header.Get("Accept-Language") != "tr" {
		t.Errorf("request: %v %v", (*seen)[0].URL, (*seen)[0].Header)
	}
	// Items 103 (bad URL scheme) and the duplicate 101 are dropped.
	if len(res.Jobs) != 2 {
		t.Fatalf("jobs = %d: %+v", len(res.Jobs), res.Jobs)
	}
	j := res.Jobs[0]
	if j.SourceID != "101" || j.Title != "Backend Engineer" || j.Company != "Acme" ||
		j.URL != srv.URL+"/jobs/101" || j.LocationText != "Remote · Istanbul, Ankara" ||
		j.RemoteHint != model.RemoteRemote || j.EmploymentHint != model.EmploymentFullTime ||
		j.PostedAt == "" || j.FilterText != "go, sql" || j.DescriptionHTML != "<p>Hi</p>" || j.SalaryText != "100k" {
		t.Errorf("job 0: %+v", j)
	}
	j = res.Jobs[1]
	if j.RemoteHint != model.RemoteHybrid || j.EmploymentHint != model.EmploymentInternship || j.PostedAt != "2026-01-02T10:00:00Z" || j.Company != "Beta" {
		t.Errorf("job 1: %+v", j)
	}
}

func TestDeclUserQueriesOverrideDefaults(t *testing.T) {
	srv, seen := serve(t, map[string]string{"/api": "decl_json.json"})
	d := mustDef(t, strings.Replace(jsonDef, "%s", srv.URL, 1))
	co := d.Company()
	co.Queries = []string{"rust", "devops"}
	if _, err := (&Declarative{Def: d}).Fetch(context.Background(), http.DefaultClient, Request{Company: co}); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].URL.Query().Get("q") != "rust" || (*seen)[2].URL.Query().Get("q") != "devops" {
		t.Errorf("queries not used: %v", *seen)
	}
}

func TestDeclRSSAndAtom(t *testing.T) {
	srv, _ := serve(t, map[string]string{"/rss": "decl_feed.rss", "/atom": "decl_feed.atom"})
	rss := mustDef(t, `
id: demo-rss
name: Demo RSS
kind: rss
request: {url: `+srv.URL+`/rss}
fields:
  id: guid
  title: title
  url: link
  posted: pubDate
  tags: category
  description: content:encoded
defaults: {remote: remote, company: RSS Co}
`)
	res, err := (&Declarative{Def: rss}).Fetch(context.Background(), http.DefaultClient, Request{Company: rss.Company()})
	if err != nil || len(res.Jobs) != 1 {
		t.Fatalf("rss: %v %+v", err, res.Jobs)
	}
	j := res.Jobs[0]
	if j.SourceID != "job-1" || j.FilterText != "data, sql" || j.PostedAt != "2026-01-02T15:04:05Z" ||
		j.DescriptionHTML != "<p>Analyse things</p>" || j.RemoteHint != model.RemoteRemote || j.Company != "RSS Co" {
		t.Errorf("rss job: %+v", j)
	}

	atom := mustDef(t, `
id: demo-atom
name: Demo Atom
kind: rss
request: {url: `+srv.URL+`/atom}
fields: {id: id, title: title, url: link, posted: updated, description: summary}
`)
	res, err = (&Declarative{Def: atom}).Fetch(context.Background(), http.DefaultClient, Request{Company: atom.Company()})
	if err != nil || len(res.Jobs) != 1 || res.Jobs[0].URL != "https://example.com/jobs/2" ||
		res.Jobs[0].PostedAt != "2026-02-03T04:05:06Z" || res.Jobs[0].Company != "Demo Atom" {
		t.Fatalf("atom: %v %+v", err, res.Jobs)
	}
}

func TestDeclFetchErrors(t *testing.T) {
	srv, _ := serve(t, map[string]string{"/api": "decl_json.json", "/rss": "decl_feed.rss"})
	cases := map[string]string{
		"missing path": strings.Replace(jsonDef, "items: data.jobs", "items: data.nope", 1),
		"not an array": strings.Replace(jsonDef, "items: data.jobs", "items: meta", 1),
		"404":          strings.Replace(jsonDef, "/api?", "/gone?", 1),
		"bad mapping":  strings.Replace(jsonDef, "  url: link", "  url: nolink", 1),
		"json as rss":  strings.Replace(strings.Replace(jsonDef, "kind: json", "kind: rss", 1), "/api?", "/api?", 1),
	}
	for name, y := range cases {
		d := mustDef(t, strings.Replace(y, "%s", srv.URL, 1))
		if _, err := (&Declarative{Def: d}).Fetch(context.Background(), http.DefaultClient, Request{Company: d.Company()}); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestDeclBodyCap(t *testing.T) {
	i18n.SetCurrent("en") // the assertion below matches the English text
	t.Cleanup(func() { i18n.SetCurrent("tr") })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"a":"` + strings.Repeat("x", DeclMaxBody+10) + `"}`))
	}))
	defer srv.Close()
	d := mustDef(t, "id: big\nname: Big\nkind: json\nrequest: {url: "+srv.URL+"}\nfields: {title: a, url: a}\n")
	if _, err := (&Declarative{Def: d}).Fetch(context.Background(), http.DefaultClient, Request{}); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Fatalf("want size error, got %v", err)
	}
}

func TestDeclValidation(t *testing.T) {
	base := "id: ok-id\nname: N\nkind: json\nrequest: {url: https://example.com/x}\nfields: {title: t, url: u}\n"
	if _, err := ParseDef([]byte(base)); err != nil {
		t.Fatalf("base must be valid: %v", err)
	}
	bad := map[string]string{
		"bad id":          strings.Replace(base, "ok-id", "Bad_ID", 1),
		"no name":         strings.Replace(base, "name: N\n", "", 1),
		"html kind":       strings.Replace(base, "kind: json", "kind: html", 1),
		"unknown kind":    strings.Replace(base, "kind: json", "kind: csv", 1),
		"file scheme":     strings.Replace(base, "https://example.com/x", "file:///etc/passwd", 1),
		"credentials":     strings.Replace(base, "https://example.com/x", "https://user:pw@example.com/x", 1),
		"post":            strings.Replace(base, "request: {", "request: {method: POST, ", 1),
		"auth header":     strings.Replace(base, "request: {", "request: {headers: {Authorization: x}, ", 1),
		"cookie header":   strings.Replace(base, "request: {", "request: {headers: {cookie: x}, ", 1),
		"pages no {page}": strings.Replace(base, "request: {", "request: {max_pages: 2, ", 1),
		"too many pages":  strings.Replace(base, "request: {", "request: {max_pages: 99, ", 1),
		"no title":        strings.Replace(base, "title: t, ", "", 1),
		"no url":          strings.Replace(base, ", url: u", "", 1),
		"bad pack":        base + "pack: weird\n",
		"bad remote":      base + "defaults: {remote: maybe}\n",
		"unknown key":     base + "colour: blue\n",
		"not yaml":        "id: [unclosed",
		"too big":         base + "description: " + strings.Repeat("a", DeclMaxFileBytes) + "\n",
	}
	for name, y := range bad {
		if _, err := ParseDef([]byte(y)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestLoadDeclared(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	good := func(id string) string {
		return "id: " + id + "\nname: " + id + "\nkind: rss\nrequest: {url: https://example.com/f}\nfields: {title: title, url: link}\npack: tech\n"
	}
	write("a.yaml", good("alpha"))
	write("broken.yaml", "id: [")
	write("dup.yml", good("alpha"))
	write("clash.yaml", good("bundled-one")) // collides with the bundled id
	write("notes.txt", "ignored")
	write(".hidden.yaml", "ignored")
	if err := os.Mkdir(filepath.Join(dir, "sub.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	bundled := fstest.MapFS{"one.yaml": {Data: []byte(good("bundled-one"))}}

	c := LoadDeclared(bundled, dir)
	byFile := map[string]DeclEntry{}
	for _, e := range c.Entries {
		byFile[e.File] = e
	}
	if len(c.Entries) != 6 { // one.yaml a.yaml broken.yaml clash.yaml dup.yml sub.yaml
		t.Fatalf("entries = %d: %+v", len(c.Entries), c.Entries)
	}
	if e := byFile["one.yaml"]; e.Origin != DeclOriginBundled || e.Error != "" {
		t.Errorf("bundled: %+v", e)
	}
	if e := byFile["a.yaml"]; e.Origin != DeclOriginUser || e.Def == nil {
		t.Errorf("a.yaml: %+v", e)
	}
	for _, f := range []string{"broken.yaml", "dup.yml", "clash.yaml", "sub.yaml"} {
		if byFile[f].Error == "" || byFile[f].Def != nil {
			t.Errorf("%s must be reported as broken: %+v", f, byFile[f])
		}
	}
	cos := c.Companies()
	if len(cos) != 2 || cos[0].Slug != "x-bundled-one" || cos[1].Slug != "x-alpha" || cos[1].Pack != model.PackTech {
		t.Errorf("companies: %+v", cos)
	}
	reg := Registry{}
	c.Register(reg)
	if reg["x-alpha"] == nil || reg["x-bundled-one"] == nil || len(reg) != 2 {
		t.Errorf("registry: %v", reg)
	}
	if _, ok := c.Lookup("x-alpha"); !ok {
		t.Error("Lookup")
	}
	// A missing user folder is fine.
	if c := LoadDeclared(nil, filepath.Join(dir, "nope")); len(c.Entries) != 0 {
		t.Errorf("missing dir: %+v", c.Entries)
	}
}

func TestBundledDefinitionsValid(t *testing.T) {
	for _, e := range LoadDeclared(BundledFS(), "").Entries {
		if e.Error != "" {
			t.Errorf("bundled %s: %s", e.File, e.Error)
		}
	}
}

func TestDeclTimeAndRemote(t *testing.T) {
	for in, want := range map[string]string{
		"1760000000":    "2025-10-09T08:53:20Z",
		"1760000000000": "2025-10-09T08:53:20Z",
		"2026-01-02":    "2026-01-02T00:00:00Z",
		"garbage":       "",
	} {
		if got := declTime(in, ""); got != want {
			t.Errorf("declTime(%q) = %q, want %q", in, got, want)
		}
	}
	if got := declTime("02.01.2026", "02.01.2006"); got != "2026-01-02T00:00:00Z" {
		t.Errorf("custom layout: %q", got)
	}
	for in, want := range map[string]model.Remote{
		"true": model.RemoteRemote, "Fully Remote": model.RemoteRemote, "hybrid": model.RemoteHybrid,
		"On-site": model.RemoteOnsite, "false": model.RemoteUnknown, "not remote": model.RemoteUnknown, "": model.RemoteUnknown,
	} {
		if got := remoteFromText(in); got != want {
			t.Errorf("remoteFromText(%q) = %v, want %v", in, got, want)
		}
	}
}
