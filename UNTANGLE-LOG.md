# Untangle log, round two (2026-12-25)

state: done
base: `8beb119`

## What changed and why
- **Fetch runs have one owner** (`SourceService.start` / `activeFetch`). The scheduler slept and polled to guess
  when a fetch began and ended, the onboarding polled too, and `FetchAll` and `StartFullFetch` were copies.
- **The course of an application** (`internal/model/stage.go`): "applied", "still open" and "answered" were listed
  seven times in SQL and Go. Now one list each.
- **Follow-up notices carry job and milestone**, so `remind` no longer reads them back out of the key. The key
  prefixes that `MarkNotified` must keep are shared constants.
- **Matching runs have one begin and end** (`Engine.begin`) instead of three copies.
- **One rule each** for: shortest usable posting text, task classes, writing language of a job, mapping of parsed pay
  to columns, seniority levels in the hard filter.
- **Frontend**: `lib/openExternal`, `levelsFrom`, `offeredEmploymentTypes`, `daysUntil`, `endOfDaySuffix` replace
  copies; Today uses the live match progress instead of polling.
- **Tests**: `internal/speedtest` limits slow code against reference work instead of seconds; e2e waits only end a
  hang; fixed sleeps in two tests and the "idle" check of the chaos tests wait for the real event.
- **CI**: `genvocab -check` runs in `linux-core`.
- **Dead code**: `match.embedding` key, `ResponseKind*` in model, `maxHeaderBytes`, gross minimum wage.

## Behaviour changes
- A fetch started while another is just starting gets "already running"; it used to report success and do nothing.
  The onboarding then waits for the running fetch instead of scoring without jobs.
- Autopilot matching runs show their warning (rejected key, fallback to keywords) like the other runs.
- The inbox place filter follows a city the user corrected, as matching does.
- The number warning in interview feedback is in the language of the prep, not of the UI; its English wording is now
  the one of the message catalogue.
- Exporting an application fails when a text file cannot be written; an old letter stayed there unnoticed before.
- The shortest posting text is counted in characters, not bytes (only matters for very short Turkish texts).
- Links that do not open, and the background and update switches when saving fails, show a message. Skipped mails and
  new jobs that could not be queued leave a line in the app log.

## Checks (Linux, GTK/WebKit dev packages installed)
- Build and vet of all packages except `build/`: ok. `go build ./...` as written fails only in `build/ios` (no `main` there without
  the ios build); it fails the same way on `8beb119`, and CI excludes it.
- `go test -count=1`: all 38 packages with tests pass.
- `-race`: `match`, `pipeline`, `autopilot` complete; in `services` the fetch, scheduler, onboarding, watchlist and chaos tests.
- Windows cross vet and the `linux-core` vet with the `server` tag: ok. `genvocab -check`: up to date.
- Frontend: `npx tsc --noEmit` and `npm run build` ok. The frontend has no tests.
- Timing tests: pass with 12 busy processes on 4 cores; taking out the word filter in `quality` or the length limit in `salary` makes them fail.
- `TestBughuntR15BChaos` failed once during the work ("2 items stuck running"). It did not come back in 22 further runs
  of the new code before its idle check was changed, nor in 22 of the old code. From reading it, the items had started
  after the idle check; this was not reproduced.

## Not checked
- The app was not started: the frontend changes are only type-checked and built. Worth a look: Today during a matching
  run, the links, the two switches.
- Nothing ran on macOS or Windows. `wails3` is missing, so no bindings or events were changed.
- Tests that need typst (PDF rendering) skip here.
- The changed CI file has not run on GitHub.

## Left on purpose
- Single status literals in store SQL (`'new'`, `'ranked'`): the values are fixed by existing databases and
  migrations, and the literal is easy to find. Only the lists that were rules got an owner.
- Raw SQL in `autopilot`, `programs` and `backup`: it works on their own tables or on a foreign database file.
- `match.Engine` as second queue consumer: `ClaimNext` leaves its kind out, and its runs need their own progress and stop.
- `webfetch` importing `sources`: it builds `sources.RawJob` and uses its pay helpers, so the link is real.
- `Bulk` / `Quality` in `SettingsSnapshot`: a field pair of the binding, and changing it needs `wails3`.
- 193 names exported but used only inside their package: renaming them all costs more reading than it saves.
- `store.StateHistory` and `IsWatchedCompany` are used by tests only, but in many of them.
- The test review found no test that cannot fail for a real reason, so none was deleted.

## Open decisions for Batuhan
1. Notice period of students: the form answer states "2 hafta" when the profile has it, the letter never does
   (`apply/answers.go`, `availabilityLine` in `apply/generate.go`). Which one is right?
2. Should the CV limits (80 characters, 15 MB) and match defaults (40 jobs, 60 points) come from Go through `genvocab`?
   The frontend has copies in `cvImport.ts`, `Onboarding.tsx`, `MatchBar.tsx`, `TodayPage.tsx`, `MatchSettings.tsx`.
3. "Not a merged duplicate" (`id NOT IN (SELECT job_id FROM job_merges)`) stands in about 40 queries. A database view
   would make it impossible to forget, but needs a migration and touches every query.
