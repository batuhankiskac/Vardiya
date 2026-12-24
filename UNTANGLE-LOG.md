# Untangle log, round two (2026-12-25)

state: in progress
base: `8beb119`

## Plan
1. Baseline: build, vet, tests, frontend checks.
2. Leftovers of round one: rerank classes, default language, snap pair, follow-up day parsing,
   status literals in SQL, raw SQL outside store, waitIdle race, unused exports.
3. Load-sensitive timing tests.
4. `genvocab -check` in CI.
5. Fresh look using git history; tests that cannot catch a bug.
6. Final checks and summary.

## Progress
- Baseline on `8beb119`: all packages outside `build/` build, vet and test green on Linux (GTK/WebKit dev packages installed). `build/ios` never links with `go build ./...` (CI excludes it).
- Done: fetch runs have one owner in `SourceService`; the waitIdle sleep-poll is gone.
- Next: application-stage rule (SQL + Go copies), notification keys, rerank class, minimum posting text, CI step, timing tests.
- Done: application-stage lists, notice keys, posting length, task classes, engine begin/end, export errors, language/pay/level/city copies, frontend copies and link opening, steady timing tests, CI step.
- Next: raw SQL and second queue consumer decisions, final checks, summary.
