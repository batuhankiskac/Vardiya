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

## v0.3 design notes

- **Profile file:** `<data dir>/profile.yaml` (yaml.v3, unknown keys rejected). `profile.Normalize` is idempotent and only ever *adds* IDs:
  items `kind.slug` (`proj.webserv`), bullets `<item>.bN` with N = max used + 1 (a deleted bullet's number is never reused), skills
  `skill.slug`, answers `ans.N`. `profile.MatchVersion` hashes everything except contact details and the answer bank; it is stored in
  `settings.profile.version` and every match result remembers the version it was computed against (`jobs.match_profile`), so a profile edit
  marks results stale without deleting them.
- **CV import:** one `quality` task (`cvimport-v1`) returns facts with verbatim quotes; Go verifies quotes against the pasted text (dropped
  count shown), rejects numbers absent from a bullet's quote and technologies absent from the CV, then diffs against the profile
  (`add`/`fill`/`update`, `duplicate`). Nothing is stored before the user accepts items; accepted payloads are applied and normalized in Go.
- **Hard filters** (`match.HardFilters`): employment type, seniority, role category, location (cities + remote_ok), class year (parsed from
  "3-4. sınıf", "3. sınıf ve üzeri", "son sınıf", "yüksek lisans"), graduation window, spoken language (fails only when the language is
  absent or two CEFR bands short; Turkish is assumed), GPA (4.0 scale only), deadline. Unknown never excludes; both failed and unknown
  outcomes are stored in `match_reasons.filter`.
- **Prefilter:** cosine over cached embeddings (`embeddings` table keyed by sha256(text)+model; Ollama `bge-m3` auto-detected, or an
  OpenAI-compatible provider, or off) else BM25 over stemmed (5-rune prefix) TR/EN tokens with a small TR→EN synonym map. Scores are only
  comparable within one method; `match_pre` is shown as a quiet "ön" badge, never as a number.
- **Rerank:** task `match` (`match-v1`) on the `bulk` route (or `quality`, setting). The model returns requirements with weight
  (must/should/nice), weight source, status, fact IDs and a Turkish note. Code drops unknown fact IDs, downgrades "met/partial" without a
  valid fact to "unknown", and computes `100·Σ(w·s)/Σw` (w 3/2/1, estimated must counts as should; s met 1, partial 0.5, unknown 0.3,
  not_met 0), capped at 60 when a stated/structural must-have is not met. Constants are a starting point, not calibrated.
- **Runs:** `match.Engine` runs one batch at a time in-process (not in the SQLite queue; results persist per job, the LLM cache makes a
  re-run cheap) and emits `match:progress`. "Selected" jobs are always reranked, even when a hard filter excludes them (flagged `forced`).
  Each run reranks the top N of the not-yet-fresh candidates, so a second click reaches the next N.
- **User edits:** `SetUserField` also pins `class_years`, `graduation_window`, `gpa_min`; `MergeExtraction` keeps pinned requirement fields.

## Aggregators, Kariyer.net and source management

- **Feed sources** (`model.ATS.IsFeed()`: aggregators and platforms) are rows of `companies` like ATS boards (slug = ats id, `board: feed`) but the
  real employer travels in `RawJob.Company` and drives the canonical key, so one job seen on two feeds or on the company's own ATS merges.
  A feed is never a complete listing: the collector uses `UpsertJobs` (no closing) and `ExpireStale` (postings unseen for 30 days close).
- **Per-source config** (`companies.keywords`, `companies.queries`, `companies.disabled`, migration 0201): the yaml values only seed a fresh
  database; edits on the Sources screen survive restarts (`SyncCompanies` never overwrites them). Keyword matching: `sources.MatchKeywords`
  (word-start match, whole word up to 3 letters, "internal/international" are not "intern").
- **Attribution/terms:** Remotive (link back + name; 24 h delay; about 4 requests a day, so `MinGap` 6 h), RemoteOK (link back + name),
  Arbeitnow and Himalayas (link back), We Work Remotely (RSS). The UI shows "via <source>" and the source page as the job link.
- **Kariyer.net:** `POST candidatewebapigw.kariyer.net/search` (+ `GET /job?jobId=` for description and closing date) needs no auth; found in
  career-ops docs, re-verified 2026-12-16. Undocumented API, so: >= 2.5 s between requests, 25 rows per search, at most 20 detail requests per
  run (only for new postings that pass the keyword filter). The HTML pages are bot-protected and never fetched. The keyword search is an
  AND of word stems and does not accept a city in the phrase (returns 0), so location filtering happens on the returned postings.
- **User companies:** "Şirket ekle" (ATS type + slug, `TestCompany` fetches once and stores nothing; slug `u-<board>`). Scheduled refresh:
  setting `sources.auto_refresh_hours` (0 = off), checked every minute while the app runs.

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
- **v0.3 Profile & matching (done):** master profile with fact IDs (YAML), profile editor, import from pasted
  CV text (facts only, user confirms), hard filters in code, embedding prefilter (optional Ollama
  bge-m3 or provider embeddings; keyword fallback), LLM rubric rerank with per-requirement reasons,
  score in list + sort.
- **v0.4 Application package:** Typst one-column CV template, fact-ID selection then rephrase,
  fabrication validator, cover letter (TR/EN), form answers, missing keywords, editor with diff vs
  master, PNG preview, PDF export, text-extraction check of the PDF.
- **v0.5+:** tracker (kanban, notes, deadlines, tray + notifications), more sources (Kariyer.net if
  verified, Remotive, RemoteOK, Arbeitnow, Himalayas, HN Algolia, WWR RSS), talent-program calendar,
  answer bank, command palette, backup/export, and new ideas found along the way.
