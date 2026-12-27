# Contributing to Vardiya

Thanks for helping! Vardiya is a local-first desktop app for anyone in Turkey looking for a job, in any profession.
Please read [docs/SPEC.md](docs/SPEC.md) (rules and architecture) and [docs/GENERALIZE.md](docs/GENERALIZE.md)
(profession-neutral contract) before a larger change.

## Dev setup

- Go 1.26+, Node 20+, Wails CLI v3.1.0: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` (put `~/go/bin` on `PATH`).
- Optional: Typst for PDF CVs.
- Wails CLI is usually at `~/go/bin/wails3`. Frontend dependencies: `cd frontend && npm install`.
- `wails3 dev` runs the app with live reload. After changing Go service signatures or models, regenerate the TypeScript bindings:
  `wails3 generate bindings -clean=true -ts -i` and commit the result.

## Checks before a PR

```sh
go vet ./...
go test ./...                       # fixture-based, no network
(cd frontend && npm run build)      # type-checks and builds the UI
(cd frontend && npm run e2e:build && npm run e2e)  # drives the real app on demo data; once: npx playwright install chromium
```

Windows check from any OS: `GOOS=windows go vet $(go list ./... | grep -v /build/)`.

## Adding a source or company

First decide which of three routes fits:

| The source is...                                              | Route                                              |
|---------------------------------------------------------------|----------------------------------------------------|
| a company board on Greenhouse, Lever, Ashby, Workable, SmartRecruiters or Recruitee | add one entry to `data/companies.yaml` |
| a public **JSON API or RSS/Atom feed**                         | **declarative YAML source (no Go code)**, below    |
| an HTML-only page, needs a login/POST flow, one request per posting, or custom logic | Go adapter under `internal/sources` |

Whatever the route:

- **Verify it live.** Open the public endpoint and confirm it returns real postings. Do not add a slug you have not seen return jobs,
  and do not add sites whose terms or `robots.txt` forbid automated reading. Keep any attribution the provider asks for.
- Keep requests polite: per-host rate limit, honest User-Agent (the collector already does both; never create your own HTTP client).
- Sources that mainly serve one field (for example software jobs) belong to a *pack* (`pack: tech`) so they can be switched off for others.

### Declarative source, step by step

The full schema is in [docs/SOURCES.md](docs/SOURCES.md). Example: a JSON API at `https://jobs.example.com/api/v1/jobs?page=1` that returns

```json
{"results": [{"id": 7, "position": "Nurse", "employer": {"name": "City Hospital"}, "url": "/jobs/7",
              "city": "Ankara", "created": "2026-12-01", "contract": "Full-Time"}]}
```

1. Open the endpoint in a browser or with `curl` and note: the path to the array (`results`), the field names, how paging works.
2. Create `example-jobs.yaml`:

   ```yaml
   id: example-jobs
   name: Example Jobs
   homepage: https://jobs.example.com
   description: Public job API of Example Jobs
   kind: json
   request:
     url: https://jobs.example.com/api/v1/jobs?page={page}
     max_pages: 3
   items: results
   fields:
     id: id
     title: position
     url: url            # relative URLs are resolved against request.url
     company: employer.name
     location: city
     posted: created
     employment: contract
   ```
3. **Test locally in the app**: copy the file to the user folder (macOS `~/Library/Application Support/Vardiya/sources/`,
   Windows `%AppData%\Vardiya\sources\`, Linux `~/.config/Vardiya/sources/`; the Sources screen has an "open folder" button),
   restart, open *Kaynaklar* and fetch the new row. A broken file is listed with its error under "Özel kaynaklar".
4. **Test in code**: save a trimmed real response as `internal/sources/testdata/<id>.json` and add a test modelled on `TestDeclJSON`
   in `internal/sources/decl_test.go` (serve the fixture with `httptest`, run `Declarative.Fetch`, assert title/company/url/date).
5. To ship it to everyone, put the file in `internal/sources/bundled/` (it is embedded and `TestBundledDefinitionsValid` checks it);
   otherwise add it under `docs/examples/sources/` (checked by `TestDocExamplesValid`).
6. Run the checks below and paste the fetched job count in your PR.

Limits to know: GET only, http(s) only, no credentials or cookies, at most 10 pages, 2000 postings and 8 MB per response. HTML pages are not
supported; if the data is only in HTML, write a Go adapter: implement `sources.Source` (see `internal/sources/sources.go` for the contract),
register it in `DefaultRegistry`, add the ATS constant in `internal/model/model.go`, a fixture in `testdata/` and a test, then run
`go run ./cmd/fetchcheck -only <slug>` and paste the output in your PR.

## Rules that must not break

- **Unknown never excludes**: a filter may drop a posting only when it explicitly conflicts with the profile.
- **No fabrication**: generated text may only select and rephrase facts from the user's profile.
- **No auto-submit**: the app never submits an application or fills a form for the user.
- **Secrets**: API keys live only in the OS keychain; never log or commit them. No personal data in the repository.

## Code style

- Go: `gofmt`, small packages, table-driven tests. Keep Go services thin; logic lives in `internal/`.
- TypeScript/React: strict types, Tailwind v4, follow [docs/DESIGN.md](docs/DESIGN.md).
- **Comments and identifiers are English**, written for the next maintainer: invariants, reasons, side effects, not change history.
- **UI text is Turkish first, with English as the second language**, in sentence case, without ALL-CAPS labels. Keep copy neutral: do not
  assume a profession, a student, or a tech job. Never hard-code UI text in components: add it to `frontend/src/i18n/tr/<ns>.ts` and
  `frontend/src/i18n/en/<ns>.ts` and use `t()`; format numbers and dates with the i18n helpers, not `"tr-TR"`. Enum labels live in
  `frontend/src/i18n/*/labels.ts` (exposed by `frontend/src/lib/labels.ts`). See [docs/I18N.md](docs/I18N.md).

## Pull requests

Small, focused PRs with a short description of what and why, and the output of the checks above. Use the PR template.
Open an issue first for large or architectural changes.

Checklist:

- [ ] `go vet ./...`, `go test ./...` and `(cd frontend && npm run build)` pass
- [ ] Bindings regenerated and committed if a service signature or model changed
- [ ] New behaviour has a test (new source: fixture in `testdata/` + test)
- [ ] New UI text is in both `i18n/tr` and `i18n/en`; no hard-coded strings, no `<input type="date|time">`
- [ ] Source verified live; terms and `robots.txt` allow automated reading
- [ ] No secrets, personal data or version-number changes
