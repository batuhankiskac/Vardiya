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
