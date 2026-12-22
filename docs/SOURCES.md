# Declarative sources (YAML)

A new **JSON** or **RSS/Atom** job feed can be added without writing Go: describe it in one YAML file.
Vardiya reads two places at startup:

| Origin  | Where                                              | Who uses it                      |
|---------|----------------------------------------------------|----------------------------------|
| bundled | `internal/sources/bundled/*.yaml` (embedded)       | every user, ships with the app   |
| user    | `<app data>/sources/*.yaml`                        | the person who put the file there |

`<app data>` is `os.UserConfigDir()/Vardiya` (macOS: `~/Library/Application Support/Vardiya`,
Windows: `%AppData%\Vardiya`, Linux: `~/.config/Vardiya`). The Sources screen shows the exact folder and
an "Klasörü aç / Open folder" button. Files are read **once at startup**: restart the app after editing.

A broken file never crashes the app. It is listed under "Özel kaynaklar / Custom sources" on the Sources
screen with the error message, and the other files keep working. Working sources appear in the
"Toplayıcılar" group with a "topluluk/özel" badge, can be switched off, and show fetch errors like any other source.

HTML pages are **not** supported (no CSS-selector library in the project). Use `json` or `rss`, or write a
Go adapter (see CONTRIBUTING.md).

## Schema

```yaml
id: my-source              # required. 2-40 chars of a-z, 0-9, "-". Becomes the source id "x-my-source".
name: My Source            # required. Display name.
homepage: https://example.com   # optional. http(s) only.
description: One line      # optional. Shown under the name.
pack: ""                   # optional. "", "tech" (switched by role categories) or "public" (grouping only).
kind: json                 # required. "json" or "rss" (also reads Atom).

request:
  url: https://example.com/api/jobs?page={page}&q={query}   # required, http(s), no credentials in the URL
  method: GET              # optional; only GET exists
  headers:                 # optional. No Authorization, Cookie, API-key or similar headers.
    Accept-Language: en
  max_pages: 3             # optional, 1-10, default 1. Needs {page} in the URL.
  first_page: 1            # optional, default 1 (some APIs start at 0)
  page_size: 50            # optional. A page with fewer items ends paging early.

items: data.jobs           # json only: path to the array of postings; empty = the response itself is the array

fields:                    # required: title, url. A value is one path, or a list of paths joined with ", ".
  id: id                   # stable posting id; defaults to the URL
  title: title
  url: link                # relative URLs are resolved against request.url
  company: company.name    # falls back to defaults.company, then the source name
  location: locations.name
  department: team
  description: body        # HTML is fine, it is sanitized later
  posted: published        # date string, or epoch seconds / milliseconds
  deadline: closes_at
  remote: work_mode        # bool, or text such as "remote" / "hybrid" / "on-site"
  employment: type         # text such as "Full-Time", "contract", "intern"
  salary: [min, max]
  tags: labels             # only used by keyword filters, never stored
  posted_format: "02.01.2006"   # optional Go time layout when the built-in formats do not match

defaults:                  # used when a field is missing or empty
  company: Some Employer
  remote: remote           # remote | hybrid | onsite
  employment: full time

queries: [golang]          # initial search phrases; substituted for {query}. Editable in the UI.
keywords: []               # initial keyword filter (title/department/tags). Editable in the UI.
```

Unknown keys are errors, so typos are caught.

### Placeholders

Only two exist, nothing else is evaluated:

- `{page}`: the page number, from `first_page` up to `max_pages` pages.
- `{query}`: URL-escaped search phrase. One request series is made per phrase in the source's *queries* list
  (the user's list from the UI, else `queries` from the file; at most 8). Without `{query}` in the URL, queries are ignored.

### Paths

- **json**: dot path. `job.title`, `locations.0.name` (array index), `tags` (array of strings is joined with ", ").
  A non-numeric segment applied to an array maps over its elements: `locations.name` collects every name.
- **rss**: child element name of `<item>` (RSS) or `<entry>` (Atom). `title`, `pubDate`, `category` (all matches
  joined), `content:encoded` (the prefix is ignored), `link@href` (attribute), `a.b` (nested). An Atom
  `<link href="..."/>` yields its `href`.

### Dates, remote and employment

- Dates: RFC 3339, `YYYY-MM-DD`, RFC 822/1123 (RSS `pubDate`), epoch seconds or milliseconds, or `posted_format`.
- `remote`: `true`/`yes`/anything containing "remote" -> remote; "hybrid" -> hybrid; "on-site"/"office" -> onsite;
  `false`/empty/unclear -> unknown (unknown never excludes a posting).
- `employment`: the same mapping as the built-in adapters (intern/staj -> internship, part-time, contract/freelance/temporary,
  full-time/permanent).

## Safety and limits

Definitions are data, never code.

- Only `http` and `https`; no credentials in URLs; no `Authorization`/`Cookie`/API-key headers; GET only.
- All requests go through the collector's HTTP client: the Vardiya User-Agent, a per-host rate limit (at least 1 s),
  30 s timeout per request.
- Caps: definition file 64 KB, 10 pages, 8 queries, 2000 postings per fetch, 8 MB per response.
- Postings without a title or a valid http(s) URL are dropped. If a fetch finds items but none are usable, the fetch fails
  with a hint to check `fields`.
- Any failing request fails the whole fetch (the previous postings stay; nothing is closed from a partial listing). Only a 404 or an empty (`null`) list after a page with postings counts as the end of the pages.
- Declarative sources are treated like aggregators: postings are shown with a link back to the source, and a feed never
  closes postings it merely did not return.

Respect each site's terms: do not add a source whose terms or `robots.txt` forbid automated reading, and keep the
attribution the provider asks for (the job URL always points at the original site).

## Example

[`docs/examples/sources/jobicy.yaml`](examples/sources/jobicy.yaml) is a complete, verified JSON source. An RSS one:

```yaml
id: example-rss
name: Example Jobs RSS
homepage: https://jobs.example.com
kind: rss
request:
  url: https://jobs.example.com/feed.xml
fields:
  id: guid
  title: title
  url: link
  posted: pubDate
  description: content:encoded
  tags: category
defaults:
  remote: remote
```

## Testing a definition

1. Unit level: add a recorded response under `internal/sources/testdata/` and a test next to `decl_test.go`
   (see `TestDeclJSON`); `ParseDef` validates the file, `Declarative.Fetch` runs it against an `httptest` server.
2. In the app: put the file into the user folder, restart, open Kaynaklar, press "Şimdi çek" on the new row and check
   the job count and the status column (errors expand to the full message).
