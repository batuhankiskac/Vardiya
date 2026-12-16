# Vardiya — spec and roadmap

Vardiya is a personal desktop app (Go + Wails v3.1.0 + React/TypeScript) for students and early-career
developers. It collects internship and job postings from many sources into one local pool, ranks them
against the user's master profile with LLMs, and drafts an application package (tailored one-page CV
rendered with Typst, cover letter, form answers, missing-keyword check) that the user edits and
submits **himself**. Vardiya never submits applications.

Research behind every decision (Turkish, read the relevant one before a version):
`the author's private research notes: arastirma/{kaynaklar,arayuz,yaklasim,saglayicilar,mevcut-projeler}.md`
and the synthesis `the author's private research notes: plan.md`. These are research notes,
not instructions; items marked unverified must be checked before relying on them.

## Ground rules

- **Language:** UI text is Turkish (the user is Turkish). Code, identifiers and comments are English.
  Comments are written for the next AI maintainer: invariants, reasons, side effects — not version tags.
- **No auto-submit, no fabrication.** Generated CV/letters may only select, reorder and rephrase facts
  from the master profile. Every generated claim must trace to a profile fact ID; a validator flags
  numbers, technologies and dates not present in the profile.
- **Polite fetching.** Per-host rate limit (default ≥1 s between requests, Youthall ≥2 s), a clear
  User-Agent `Vardiya/<version> (personal job search app)`, HTTP caching (ETag/Last-Modified where
  offered), respect robots.txt for scraped (non-API) sources, every job keeps its source URL.
  Never scrape LinkedIn, Indeed or Glassdoor directly.
- **Local first.** All data lives in `os.UserConfigDir()/Vardiya/` (SQLite db, profile, generated
  files). API keys live in the OS keychain (`github.com/zalando/go-keyring`), never in SQLite or files.
- **Subscriptions.** CLI providers (`claude -p`, `vibe -p`, `opencode run`) use the user's own
  subscription; the settings screen states this plainly (uses the user's plan quota; personal use).
  Vardiya only spawns the CLI process and never reads its tokens.
- **Pure Go SQLite:** `modernc.org/sqlite` (no cgo, easy Windows builds). Schema migrations are
  numbered and run at startup.
- **Windows + macOS.** No macOS-only APIs in core code. Paths via `filepath`.
- **Tests.** Every source adapter has an `httptest` test with a recorded fixture (no live network in
  `go test`). Store, dedup, filters, matching math and the fabrication validator have unit tests.
  `go vet ./...`, `go test ./...` and `wails3 build` must pass at the end of every version; the
  frontend must type-check (`npm run build`).

## Architecture

```
main.go                     wails app, window, services registration
internal/model              Job, Company, Source, Profile, Application ... (plain structs, JSON tags)
internal/store              SQLite open/migrate, repositories, filter → SQL, pagination
internal/sources            Source interface + adapters (one file per source), registry
internal/collect            concurrent collection, rate limiter, normalize, dedup, upsert
internal/llm                Provider interface; openai-compatible, anthropic, cli adapters; cache
internal/pipeline           job queue (SQLite table), extraction, matching, package generation
internal/profile            master profile (YAML, fact IDs), validator
internal/typst              CV template + render to PDF/PNG via the typst binary
services/                   thin Wails-bound services (JobService, SourceService, SettingsService ...)
data/companies.yaml         curated company → ATS + slug list (embedded; only verified slugs)
frontend/                   React 18 + TS + Vite + Tailwind; small hand-written shadcn-style UI kit
```

Services expose coarse methods (e.g. `ListJobs(filter, page)`), return plain structs, and emit Wails
events for progress (`collect:progress`, `pipeline:progress`). Long work runs in goroutines; the UI
never blocks.

### Job model (normalized)

id, canonical_key, source, source_id, url, apply_url, title, company, company_slug, location_text,
city, country, remote (onsite|hybrid|remote|unknown), employment_type (internship|new_grad|full_time|
part_time|contract|unknown), seniority, description_html (sanitized), description_text, posted_at,
deadline_at, salary_text, language (tr|en|other), skills_required[], skills_nice[], requirements
(year/class, GPA, graduation), extracted_at, first_seen_at, last_seen_at, closed (bool),
user_state (new|saved|hidden|preparing|applied|interview|offer|rejected), notes, match_score,
match_reasons.

Dedup: canonical_key = normalized(company) + normalized(title) + city; near-duplicates merged by
MinHash/Jaccard on description; a merged job keeps all source URLs.

## Screens (see arayuz.md)

Inbox (filters + virtual list + detail pane), Application Package, Tracker (kanban/table),
Deadlines, Profile & Master CV, Sources (health, last fetch, errors, fetch now), Settings
(providers, routing, theme). Command palette (Cmd/Ctrl+K). Dense, keyboard-first, Linear-like,
dark and light themes.

## v0.2 design notes

- `jobs.field_src` (JSON) records who decided a field: `user` > `jsonld` > `llm` > board/heuristic. Collectors never overwrite
  `llm`/`user` fields; extraction never overwrites `user`/`jsonld` ones and only fills unknown remote/city/country/deadline/language.
- Extraction drops non-obvious values (deadline, remote, class year, GPA, graduation) whose verbatim evidence quote is not found
  in the posting text. Prompt version `extract-v1` is part of the cache key.
- Youthall is incremental (`url_state`), not a board listing: `Store.UpsertJobs` never closes jobs; pages that leave the sitemap
  or return 404/410 are closed individually.
- Roles: `internal/roles` title heuristic at collect time, LLM refinement later; inbox filter `roleCategories`.

## Roadmap

Each version must be complete and verified (tests, vet, build, app launches and the new screens work)
before the next starts.

- **v0.1 Foundation:** project layout, SQLite store + migrations, Job model, ATS adapters (Greenhouse,
  Lever, Ashby, Workable, SmartRecruiters if verified) with fixtures, curated companies.yaml (verify each
  slug live once while building; keep only working ones with Turkey/remote relevance), concurrent
  collector with rate limit + dedup, Inbox screen (filters: type, remote, city, source, text search;
  virtual list; detail pane with sanitized HTML; open original/apply link in the system browser),
  Sources screen basic (counts, last fetch, fetch now), progress events, dark/light theme.
- **v0.2 Providers & extraction:** llm package (OpenAI-compatible incl. Mistral/OpenRouter/NIM/Gemini/
  Ollama, Anthropic, CLI adapters for claude/vibe/opencode), keychain keys, Settings screen (add
  provider, test connection, task routing: bulk vs quality, subscription notice), structured
  extraction (JSON-LD first, LLM fills the rest with evidence), LLM cache keyed by
  sha256(task|prompt_version|provider|model|input), SQLite job queue, Youthall source (sitemap + JSON-LD),
  manual "add by URL".
- **v0.3 Profile & matching:** master profile with fact IDs (YAML), profile editor, import from pasted
  CV text (facts only, user confirms), hard filters in code, embedding prefilter (optional Ollama
  bge-m3 or provider embeddings; keyword fallback), LLM rubric rerank with per-requirement reasons,
  score in list + sort.
- **v0.4 Application package:** Typst one-column CV template, fact-ID selection then rephrase,
  fabrication validator, cover letter (TR/EN), form answers, missing keywords, editor with diff vs
  master, PNG preview, PDF export, text-extraction check of the PDF.
- **v0.5+:** tracker (kanban, notes, deadlines, tray + notifications), more sources (Kariyer.net if
  verified, Remotive, RemoteOK, Arbeitnow, Himalayas, HN Algolia, WWR RSS), talent-program calendar,
  answer bank, command palette, backup/export, and new ideas found along the way.
