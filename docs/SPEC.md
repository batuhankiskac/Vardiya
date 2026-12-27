# Vardiya — spec and roadmap

Vardiya is a local-first desktop app (Go + Wails v3.1.0 + React/TypeScript) for anyone in Turkey looking for
a job, in any profession and at any career stage (student, new graduate, experienced, career changer). It
collects postings from many sources into one local pool, ranks them against the user's master profile
with LLMs, and drafts an application package (tailored one-page CV rendered with Typst, cover letter,
form answers, missing-keyword check) that the user edits and submits themselves. Vardiya never
submits applications. Student-only features (Programs, class-year/GPA filters, internship fields) and
tech-only sources are modes of the same app, switched on by the profile; see `docs/GENERALIZE.md`.

## Ground rules

- **Language:** UI text is Turkish (the users are in Turkey). Code, identifiers and comments are English.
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
- **Subscriptions.** CLI providers (`claude -p`, `codex exec`, `agy`, `gemini -p`, `copilot`, `qwen -p`,
  `grok`, `vibe -p`, `opencode run`) use the user's own subscription; the settings screen states this
  plainly (uses the user's plan quota; personal use). Vardiya only spawns the CLI process and never
  reads, copies or stores its tokens. ToS / gray-area notes are information only and never block.
- **Pure Go SQLite:** `modernc.org/sqlite` (no cgo, easy Windows builds). Schema migrations are
  numbered and run at startup.
- **Windows + macOS.** No macOS-only APIs in core code. Paths via `filepath`.
- **Tests.** Every source adapter has an `httptest` test with a recorded fixture (no live network in
  `go test`). Store, dedup, filters, matching math and the fabrication validator have unit tests.
  `go vet ./...`, `go test ./...` and `wails3 build` must pass at the end of every version; the
  frontend must type-check (`npm run build`).

## LLM providers (catalog: `internal/llm/presets.go`, checked Dec 2026)

Presets carry a `group` and are listed in this order: **Abonelikler (CLI)** → **API anahtarı** →
**Yerel** (`llm.PresetGroups`, also in `SettingsSnapshot.presetGroups`). A preset `note` is a short
Turkish info line (ToS, gray area); `plan: true` marks flat-rate plan keys (no dollar estimate).

**Subscription CLIs** (`internal/llm/cli.go`, `cli_more.go`). Every adapter: non-interactive mode,
empty temp dir as cwd (removed afterwards), no auto-approval of tools, timeout via context (+ the
CLI's own limit when it has one), JSON extracted/validated by the Manager, detection = binary on
PATH/known dirs + `--version` (cached). Variables that would switch billing to the paid API are
stripped from the child env (`cliKinds[k].StripEnv`).

| Kind | Invocation | Schema | Stripped env | Source |
|---|---|---|---|---|
| cli_claude | `claude -p --output-format json --tools "" --strict-mcp-config ...` (stdin) | `--json-schema` | ANTHROPIC_API_KEY, ANTHROPIC_AUTH_TOKEN | code.claude.com/docs/en/headless |
| cli_codex | `codex exec --skip-git-repo-check --ephemeral --ignore-user-config --ignore-rules --sandbox read-only --cd <tmp> --json -c features.<shell_tool and others>=false -c web_search=disabled [-m] [--output-schema f] -` (stdin); strict-schema rejection → one retry with prompt instructions | `--output-schema` | OPENAI_API_KEY, CODEX_API_KEY | `codex exec --help` 0.154.0, live |
| cli_agy | `agy --input-format stream-json --output-format stream-json --disable-slash-commands --sandbox --settings <deny file, command, URL and MCP tools> --print-timeout Ns [--model] [--json-schema] --print=`; stdin = `{"event":"user","message":{"role":"user","content":...}}` (never `--mode auto` / `--dangerously-skip-permissions`) | `--json-schema` | GEMINI_API_KEY, GOOGLE_API_KEY | `agy --help` 1.5.32, live |
| cli_gemini | `gemini -p "<trailer>" -o json --approval-mode plan --policy <deny all> --allowed-mcp-server-names none --extensions none [-m]` (prompt on stdin, -p appended; `GEMINI_CLI_TRUST_WORKSPACE=true` for the temp dir) | prompt | GEMINI_API_KEY, GOOGLE_API_KEY, GOOGLE_GENAI_USE_VERTEXAI, GOOGLE_APPLICATION_CREDENTIALS | geminicli.com/docs/cli/headless, cli-reference |
| cli_copilot | `copilot -s --no-ask-user --available-tools none --disable-builtin-mcps [--model]` (prompt on stdin; no `--allow-*`) | prompt | COPILOT_ALLOW_ALL, COPILOT_ASSISTED_APPROVAL (GH tokens are the subscription) | docs.github.com … run-cli-programmatically |
| cli_qwen | `qwen -p "<trailer>" -o json --approval-mode plan --core-tools none --allowed-mcp-server-names none --extensions none [-m]` (stdin); output parsed like Claude's array form | prompt | OPENAI_API_KEY, OPENAI_BASE_URL, OPENAI_MODEL | qwenlm.github.io/qwen-code-docs (headless, auth) |
| cli_grok | `grok --no-auto-update --prompt-file f --output-format json --cwd <tmp> --tools todo_write --disallowed-tools run_terminal_cmd --no-subagents --disable-web-search [-m]` | prompt | XAI_API_KEY | docs.x.ai/build/cli/headless-scripting |
| cli_vibe | unchanged | prompt | – | – |
| cli_opencode | `opencode run --format json --dir <tmp> --agent vardiya [-m]`; `OPENCODE_CONFIG_CONTENT` defines that agent with every tool denied | prompt | – | checked with 1.19.6 |

Not added: **Cursor CLI** (cursor.com/docs/cli now redirects to xAI's Grok Build docs; no current
print-mode reference to verify), **Kimi Code CLI** (`kimi -p` always runs with auto permission and
cannot be combined with `--plan`, so tools cannot be disabled), **Alibaba Coding Plan** (terms forbid
custom application backends and batch calls; may block the key), **Perplexity** (Sonar Chat
Completions ended 2026-09-27; Agent API is not chat-completions compatible).

**Plan keys** (OpenAI-compatible, `plan: true`, note shown): OpenCode Go
`https://opencode.ai/inference/go/openai/v1` (`kimi-k3`; sends `User-Agent: Vardiya …` and a
per-call `x-opencode-session`; the connection test appends the 5-hour/weekly/monthly meters from
`GET /inference/go/v1/usage`), Kimi Code `https://api.kimi.ai/coding/v1` (`kimi-for-coding`), Z.ai GLM
Coding Plan `https://api.z.ai/api/coding/paas/v4` (`glm-5.4`, json_object).

**API keys** (base URL · default model · struct mode): OpenAI `api.openai.com/v1` · gpt-6-luna ·
schema; Anthropic (native) · claude-haiku-4-5; Gemini · gemini-flash-latest · schema; Mistral ·
mistral-small-latest · schema; DeepSeek · deepseek-chat · json_object; xAI `api.x.ai/v1` ·
grok-4.20-0309-non-reasoning · schema; OpenRouter · openai/gpt-6-luna · schema; Vercel AI Gateway
`ai-gateway.vercel.sh/v1` · openai/gpt-6-luna · schema; Groq · llama-3.3-70b-versatile · schema;
Cerebras `api.cerebras.ai/v1` · qwen-3.8-27b · schema; Together `api.together.ai/v1` ·
MiniMaxAI/MiniMax-M3.1-Flash · schema; Fireworks `api.fireworks.ai/inference/v1` ·
accounts/fireworks/models/kimi-k2p5 · schema; SambaNova `api.sambanova.ai/v1` · MiniMax-M3.1-Flash ·
prompt; NVIDIA NIM · prompt; Hugging Face `router.huggingface.co/v1` ·
deepseek-ai/DeepSeek-V4.1-Flash:cheapest · prompt; Nebius `api.tokenfactory.nebius.com/v1/` · (user
picks) · prompt; Novita `api.novita.ai/openai` · deepseek/deepseek-v4.1-flash · prompt; OpenCode Zen
`opencode.ai/inference/openai/v1` · deepseek-v4.1-flash · prompt; Moonshot `api.moonshot.ai/v1` ·
kimi-k3.1-pro · json_object; Z.ai `api.z.ai/api/paas/v4` · glm-5.3-flash · json_object; Alibaba Model
Studio `dashscope-intl.aliyuncs.com/compatible-mode/v1` · qwen-plus · prompt; MiniMax
`api.minimax.io/v1` · MiniMax-M3.1-Flash · prompt; Cohere `api.cohere.ai/compatibility/v1` ·
command-a-plus-05-2026 · json_object; Azure OpenAI `https://<resource>.openai.azure.com/openai/v1/` ·
(deployment name) · schema. Local: Ollama, LM Studio (unchanged).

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

## v0.4 design notes

- **Template** (`internal/typst/cv.typ`, original work): one column, real text, standard headings in the CV language (Education/Experience/
  Projects/Skills/Languages, Eğitim/Deneyim/Projeler/Beceriler/Diller), no tables, no icons, contact in the body, dates right-aligned on
  the title line (`MM/YYYY – MM/YYYY`). Data is one JSON file (`typst.CV`); the template only lays it out. Font: "Libertinus Serif", embedded
  in every official typst build; `--ignore-system-fonts` makes macOS and Windows output identical, and a build without it fails loudly.
  **Ligatures are off**: with the Turkish locale the "fi" ligature was extracted as "fii" ("filtreleme" -> "fiiltreleme"), which is what an ATS
  would index. Font size steps down 10.5 -> 8.5 pt until the CV fits one page; if it never does, the preview warns.
- **typst binary**: custom path (setting `typst.path`) > PATH > usual install dirs (a GUI app does not inherit the shell PATH) > the copy the app
  installed itself (`internal/typst/install.go`: pinned version, SHA-256 checked, only on the user's click). Missing:
  Turkish error with `brew install typst` / `winget install --id Typst.Typst`.
- **Generation** (`internal/apply`, quality route unless noted; each step is an `llm.Task` with its own prompt version):
  1. *select* (`apply-select-v1`): job + profile facts -> ordered bullet IDs, emphasised skill IDs. Code drops unknown IDs, education/skill/language
     IDs, item IDs of items that have bullets, and anything over the caps (9 bullets, 4 per item); a reply without any valid bullet triggers the repair retry.
  2. *rephrase* (`apply-rephrase-v1`): one call for all selected bullets, EN or TR (default from the posting language, user can switch), each output
     carries its `fact_id`; allowed technology names (the fact's tech plus profile/built-in aliases) are listed per fact; a missing fact fails validation
     and falls back to the master text.
  3. *faithfulness check* (optional, `bulk` route, `apply-entail-v1`): one batched call over the rephrased bullets; verdict + reason stored with a hash
     of the judged text, so an edit makes it stale. Turn off in Settings. Not per-bullet calls: the batch is cached as one request.
  4. *letter* (`apply-letter-v1`): 120-200 words requested, hard limit 250 enforced in `Task.Validate` (with the banned-phrase list) so a violation
     is repaired once; cites fact IDs; the user's own motivation note is the only source of motivation.
  5. *answers* (`apply-answers-v1`): answer bank first (keyword match on the bank question, each bank entry used once), availability from the
     preferences (`earliest_start`, internship months), salary left empty, the rest generated from cited facts (empty text allowed: "write it yourself").
- **Fabrication validator** (`validate.go`, pure Go, `Check`): every text is checked against a `Corpus` (source = cited facts + their item header,
  profile = all facts, job = the posting). Findings: numbers/percentages/years (normalised: `10k` = `10,000` = `10.000`, number words in EN/TR,
  digits glued to names like `C++98`/`HTTP/1.1` are ignored), month names, technology names (built-in list + profile skills/aliases/tech; synonym groups;
  `Go`, `R`, `C`, `Rust` ... need upper case), capitalised names/acronyms, seniority wording, banned generic phrases. Severity: `error` = nowhere in the
  profile; `warn` = elsewhere in the profile (mix-up) or, in letters/answers only, in the posting. A technology that only the posting mentions is an
  *error* in a CV bullet and a *warning* in prose. Folding via `textnorm` (diacritics, İ/ı); Turkish suffixes are handled by 5-rune stems.
- **Persistence**: table `applications` (one row per job; selection, bullets, letter, answers as JSON; status draft|ready|applied; profile version; pdf path).
  User edits live in the same columns and always win: each bullet keeps `generated` next to `text`, regeneration is per section ("cv", "letter",
  "answers") and the UI asks before discarding edits. Flags are computed on every read, never stored. Files: `<data dir>/applications/<company>-<title>-<jobID>/`
  (`<name>-cv-<lang>.pdf`, `on-yazi.txt`, `form-cevaplari.txt`). "Başvuruldu" sets the job's `user_state` to `applied`; undoing returns it to `preparing`.
- **ATS check**: the PDF text is re-read (`pdftotext` when installed, else pure-Go `ledongthuc/pdf`, BSD-3) and compared with what was rendered: name,
  e-mail, headings present and in order, entry titles in order, every Turkish letter survived, no U+FFFD/`(cid:`, key skills found, one page.
  This shows the PDF is machine-readable; it is not proof of how any specific ATS parses it.
- **No submit**: nothing in this version sends anything. "İlana git" / "Başvuru sayfası" open the posting in the system browser.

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

## E-mail import and quality flags

- **E-mail import** (`internal/emailimport`, no OAuth): .eml/.mbox files, pasted e-mail text or an optional read-only IMAP folder
  (`go-imap/v2`, `EXAMINE` + `BODY.PEEK`, only UIDs above the remembered one, password in the OS keychain under `email-imap-password`).
  `Classify` canonicalizes links per site (LinkedIn `/jobs/view/<id>`, Indeed `viewjob?jk=`, Glassdoor `job-listing/j?jl=`, Kariyer.net
  `/is-ilani/...-<id>`, Youthall paths) and unwraps tracking redirects whose target is a query parameter; unknown hosts are dropped.
  Jobs get source `email:<site>`, the e-mail date as `posted_at` (an upper bound) and the e-mail text as description. LinkedIn, Indeed and
  Glassdoor pages are never fetched; Kariyer.net and Youthall pages are fetched through the polite fetcher and fall back to the e-mail data.
  The UI payload is not trusted: `Pipeline.AddEmailJob` re-classifies the link and derives the fetch policy from it.
- **Quality flags** (`internal/quality`, pure Go; `internal/qualityscan` stores them in `job_flags`): `stale` (posted > 60 days and no deadline to come, or not seen
  in the board's last successful fetch), `duplicate` (same company, different source, near-identical title or similar title + description;
  group id = lowest job id), `suspicious` (no company, fees/deposits, free-mail-only contact, "ücret karşılığı eğitim" style wording),
  `no_apply_link`. Flags are hints; the inbox filter "Şüphelileri gizle" uses them. Rescans run at startup, after every fetch run and after
  e-mail imports. "Birleştir" records a row in `job_merges`: the duplicate is hidden everywhere and its links show on the kept job.

## v0.7 design notes

- **Application-response email tracking:** `internal/emailimport` classifies TR/EN response emails conservatively
  (interview invitation needs invitation language; offer phrases reject "offer you an interview"; reschedule/update
  suppresses soft-rejection; explicit ack/rejection precedence). IMAP uses a separate response state key and does not
  restrict senders to the job-alert list (same read-only folder/config, `BODY.PEEK`, 100/check cap, 30d first lookback).
  `services.EmailService.CheckResponses` matches applied/interview jobs by normalized company/slug/registered domain
  (public-suffix aware) and applies only monotonic transitions through `Store.SetUserState` (`applied→interview/offer`,
  `interview→offer`, `applied|interview→rejected`); every processed message is recorded in `email_responses` (migration
  1001, PK `message_id`), unmatched/ambiguous messages keep `job_id=0`. Hourly background scan runs only when IMAP
  config+password exist.
- **Follow-ups & calendar:** applied jobs at >=7 and >=14 days since `AppliedAt` emit notices with stable keys
  `followup:<jobID>:<appliedAt>:<milestone>` through the existing `notified` dedup; future `next_action_at` suppresses
  them. `.ics` export is dependency-free RFC 5545 (CRLF, 75-octet UTF-8-safe folding, TEXT escaping, stable UIDs,
  all-day DATE vs UTC times) from tracked deadlines/next actions and tracked program windows.
- **Funnel & calibration:** `store.FunnelJobs` + `insights.Funnel` count ever-reached stages (union of current
  `user_state` and `job_state_history.to_state`). Score buckets/threshold advice only use `match_status='ranked'` scores
  (unranked placeholder zeros are NULL); rates use the ever-applied cohort as numerator/denominator so they stay 0..1.
  Threshold advice requires `FunnelMinSample=10` scored applied jobs and a positive outcome. `match.ScoringConfig`
  (must/should/nice weights >0, status values 0..1, cap 1..100; defaults 3/2/1, 1/.5/.3/0, 60) is stored in
  `match.settings`; omitted zero legacy blocks default, partial invalid blocks are rejected. `RescoreRanked` recomputes
  scores/capped flags from stored rubric rows without LLM calls and preserves rubric rows.
- **Interview prep & company card:** prompts are v2 and include company name/website/notes; generation takes `lang`
  (`tr`/`en`, empty = posting heuristic); `Prep` gains `Ask[]` (grounded, deduped, 8 max, 240 runes, invented numbers
  rejected) and `Feedback.Rubric` (1–5 structure/evidence/result/clarity + notes, validated/sanitized); feedback prompt
  and code warnings follow the prep language; ungrounded fallback guidance is TR or EN. Legacy stored preps/feedback
  deserialize with new fields empty. Company card adds ever-reached counts, outcomes, recent transitions (SQL over
  `job_state_history`) and `notesUpdatedAt`.
- **Company watchlist:** `watched_companies(company_slug PK, company_name, created_at)` (migration 1002). SourceService
  exposes `Watchlist/WatchCompany/UnwatchCompany`; after each fetch run (even if it returns an error/cancel after work,
  using `context.WithoutCancel`) new open jobs for watched slugs with `first_seen_at >= runStart` notify through the
  main-wired notifier with `notified` key `watch:<jobID>` marked only after a successful send; nil notifier does
  nothing.
- **Profile variants:** default profile stays `profile.yaml` (slug `main`); extra variants live at
  `profiles/<slug>.yaml` (slug `[a-z0-9-]{1,32}`, `main`/`default` reserved), active pointer `profile.active` (atomic
  write). `profile.File.Load/Save` transparently target the active variant; corrupt/missing active variant surfaces a
  clear error. `ProfileService` adds `Variants/CreateVariant/SetActiveVariant/DeleteVariant` and syncs
  `settings.profile.version` to the active variant's `MatchVersion`. `applications.profile_variant` (migration 1003)
  captures the variant loaded at the start of generation/regeneration (never re-read after LLM calls); saves/status
  updates preserve it. Backups include `profile.active`, valid `profiles/*.yaml` files and the user's `sources/*.yaml`;
  restore clears stale variant files and replaces `sources/` when the archive carries one (older archives leave the
  live sources alone), while reset drops only the database and keeps the profile, the pointer and all variant files.
- **Sources & Youthall:** SecretCV (robots-respecting category pages only, no query/search pagination, JSON-LD details,
  <=10 details/run, 3s host interval, jsonld provenance recorded in `RawJob.Structured`) and İŞKUR (stateless ASP.NET
  form POST search + public detail, <=10 details, 3s interval, employer hidden → company İŞKUR) adapters; new
  postings beyond the per-run detail cap are not stored so later runs fetch their details, and listing-only refreshes
  preserve previously stored descriptions. Eleman.net is intentionally absent (ToS forbids copying/storage). Kariyer
  Kapısı (`kariyerkapisi`, kamu işe alım, `pack: public` = UI grouping only, never switched by role categories): one
  unauthenticated JSON POST returns all active calls (the public İşe Alım page's own request; the official RSS lacks
  deadlines), `bitTarih` → deadline, <=15 call-text details/run for new on-portal postings, 2s host interval.
  Not added: ilan.gov.tr (no feed, sitemaps 404, internal SPA API; kamu personel calls are mirrored on Kariyer Kapısı),
  yenibiris.com (Cloudflare blocks an honest UA), Careerjet/Jooble (robots disallow job/search/RSS pages; APIs need a
  partner key). Curated
  Workable boards verified live 2026-12-19 added to `companies.yaml`. Scheduler: fresh DB startup runs FetchAll then
  Youthall; scheduled refresh still attempts Youthall when FetchAll fails/busy (decision logic unit-tested with fake
  hooks).
- **Inbox/data polish:** `JobFilter.HideStale` excludes `stale` flags (default on in frontend; focus-job and palette
  overrides off; old saved views keep their stored value). `qualityscan` calls `CloseOldStaleJobs` after flag replacement:
  closes only `user_state='new'`, open, untracked, unapplied jobs having a `stale` flag and parsed `posted_at` older than
  60 days, with the exclusions rechecked atomically in the UPDATE. Scheduled backup (`data.auto_backup_hours` 0/24/168,
  `data.last_auto_backup`) runs from DataService startup, writes `backups/auto-*.zip` via PreBackup and prunes to the
  newest 10. Jobs CSV export is UTF-8 BOM, 23 columns, `encoding/csv` quoting, prefixes `'` to string cells starting with
  `= + - @` tab/CR, keeps numeric cells numeric.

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
- **v0.4 Application package (done):** Typst one-column CV template, fact-ID selection then rephrase,
  fabrication validator, cover letter (TR/EN), form answers, missing keywords, editor with diff vs
  master, PNG preview, PDF export, text-extraction check of the PDF.
- **v0.5+:** tracker (kanban, notes, deadlines, tray + notifications), more sources (Kariyer.net if
  verified, Remotive, RemoteOK, Arbeitnow, Himalayas, HN Algolia, WWR RSS), talent-program calendar,
  answer bank, command palette, backup/export, and new ideas found along the way.
