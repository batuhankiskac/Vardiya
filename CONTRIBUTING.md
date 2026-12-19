# Contributing to Vardiya

Thanks for helping! Vardiya is a local-first desktop app for anyone in Turkey looking for a job, in any profession.
Please read [docs/SPEC.md](docs/SPEC.md) (rules and architecture) and [docs/GENERALIZE.md](docs/GENERALIZE.md)
(profession-neutral contract) before a larger change.

## Dev setup

- Go 1.26+, Node 20+, Wails CLI v3.1.0: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` (put `~/go/bin` on `PATH`).
- Optional: Typst for PDF CVs.
- `wails3 dev` runs the app with live reload. After changing Go service signatures or models, regenerate the TypeScript bindings:
  `wails3 generate bindings -clean=true -ts -i` and commit the result.

## Checks before a PR

```sh
go vet ./...
go test ./...                       # fixture-based, no network
(cd frontend && npm run build)      # type-checks and builds the UI
```

Windows check from any OS: `GOOS=windows go vet $(go list ./... | grep -v /build/)`.

## Adding a source or company

1. Find the company's public job board (Greenhouse, Lever, Ashby, Workable, SmartRecruiters, Recruitee) or a platform page.
2. **Verify it live.** Open the board's public endpoint and confirm it returns real postings. Do not add a slug you have not seen
   return jobs, and do not add sites whose terms or `robots.txt` forbid automated reading.
3. Add it to `data/companies.yaml` (or write a new adapter under `internal/sources` with a fixture in `testdata/` and a test).
4. Run `go run ./cmd/fetchcheck -only <slug>` and paste the output in your PR.
5. Keep requests polite: per-host rate limit, identify honestly, respect `robots.txt`.

Sources that mainly serve one field (for example software jobs) belong to a *pack* (`pack: tech`) so they can be switched off for others.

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
