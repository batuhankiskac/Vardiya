import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Search, Loader2, Bookmark, BookmarkCheck, Inbox as InboxIcon, SearchX, SlidersHorizontal } from "lucide-react";
import { JobService, ProfileService, SavedSearchService, SourceService, model, type profile } from "../../lib/api";
import { deriveStageInfo, isStudentMode, wantedSeniority } from "../../lib/stage";
import { seniorityLabels } from "../../lib/labels";
import { Button } from "../../components/ui/button";
import { topDialog } from "../../components/ui/dialog";
import { EmptyState } from "../../components/EmptyState";
import { Input } from "../../components/ui/input";
import { Kbd } from "../../components/ui/kbd";
import { Select } from "../../components/ui/select";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { cn } from "../../lib/cn";
import { FilterPanel } from "./FilterPanel";
import { JobList, type JobListHandle } from "./JobList";
import { JobDetail, openExternal } from "./JobDetail";
import { useJobs } from "./useJobs";
import { ExtractBar } from "./ExtractBar";
import { MatchBar } from "./MatchBar";
import { NameDialog } from "../saved/ViewDialogs";
import { defaultFilter, normalizeFilter, sameFilter } from "../saved/viewFilter";
import { emitCommand, useCommand } from "../../lib/commands";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { fmtNumber, t as translate, tRich, useT } from "../../i18n";

const FILTERS_KEY = "vardiya.inbox-filters";
const FIT_KEY = "vardiya.inbox-fit";

/**
 * Coalescing window for progress-driven refetches. The progress events are
 * emitted after the backend committed the writes they report (collect emits
 * after fetchOne's store writes, the pipeline's publish reads the committed
 * queue counts, match publishes after SaveMatch + CompleteItem), so this delay
 * no longer covers an emit/commit race: it only merges bursts of events from
 * concurrent workers into one refetch.
 */
const PROGRESS_DEBOUNCE_MS = 250;

/** The remembered "Fits me" choice; on unless the user switched to "All". */
function readFitPref(): boolean {
  try {
    return localStorage.getItem(FIT_KEY) !== "0";
  } catch {
    return true;
  }
}

/**
 * The "Fits me" preset: the profile's preferences mapped onto the existing
 * filter fields, mirroring the hard filters of internal/match ("unknown never
 * excludes": unknown type, role and city stay in). Without a profile only senior
 * postings are dropped.
 */
function fitFields(p: profile.Profile | null): Partial<model.JobFilter> {
  const prefs = p?.preferences;
  const types = prefs?.employmentTypes ?? [];
  const roles = prefs?.roleCategories ?? [];
  // No city means every place, so remote work alone is no restriction.
  const cities = prefs?.cities ?? [];
  const places = cities.length ? [...cities, "unknown", ...(prefs?.remoteOk ? ["remote"] : [])] : [];
  // Senior postings are hidden only when the user does not want senior-or-above levels.
  const wantsSenior = wantedSeniority(p).some((l) => ["senior", "lead", "manager", "director"].includes(l));
  return {
    types: types.length ? ([...types, "unknown"] as model.EmploymentType[]) : [],
    roleCategories: roles.length ? [...roles, "other", ""] : [],
    places,
    hideSenior: p ? !wantsSenior : true,
  };
}

const fitKeys = ["types", "roleCategories", "places", "hideSenior"] as const;

/**
 * Quick seniority chips derived from the profile's wanted seniority. Internship / New grad
 * (employment type) appear only in student mode; "junior" also matches interns in the
 * store filter. Mid and above use their seniority slug (store support: see report).
 */
function levelChipsFor(p: profile.Profile | null): { value: string; label: string }[] {
  const t = translate;
  const wanted = wantedSeniority(p);
  const chips: { value: string; label: string }[] = [];
  if (isStudentMode(p)) {
    chips.push({ value: "internship", label: t("inbox.page.chipInternship") }, { value: "new_grad", label: t("inbox.page.chipNewGrad") });
  }
  if (wanted.includes("junior") || wanted.includes("intern")) chips.push({ value: "junior", label: t("inbox.page.chipEntry") });
  for (const l of ["mid", "senior", "lead", "manager", "director"]) {
    if (wanted.includes(l)) chips.push({ value: l, label: seniorityLabels[l] });
  }
  return chips;
}

/** Quick location chips: the profile's cities plus "Remote" when remote work is fine. */
function placeChipsFor(p: profile.Profile | null): { value: string; label: string }[] {
  const chips = (p?.preferences?.cities ?? []).slice(0, 4).map((c) => ({ value: c, label: c }));
  if (p?.preferences?.remoteOk || chips.length === 0) chips.push({ value: "remote", label: translate("inbox.page.chipRemote") });
  return chips;
}

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: string }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cn(
        "h-6 cursor-default rounded-sm border px-2 text-[12px] font-semibold transition-colors duration-100",
        on ? "border-lacivert bg-accent-soft text-lacivert" : "border-grid-strong/70 text-ink hover:bg-hover",
      )}
    >
      {children}
    </button>
  );
}

function isTyping(e: KeyboardEvent): boolean {
  const t = e.target as HTMLElement | null;
  return !!t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable);
}

/** The user types in the job detail or has one of its dialogs open. */
function detailInUse(): boolean {
  const detail = document.querySelector("[data-job-detail]");
  if (!detail) return false;
  const el = document.activeElement;
  return (!!el?.matches("input, textarea, select") && detail.contains(el)) || detail.contains(topDialog() ?? null);
}

interface Props {
  progress: model.FetchProgress;
  pipeline: model.PipelineProgress;
  matching: model.MatchProgress;
  active: boolean;
  onOpenProfile: () => void;
  /** The loaded profile (null = none yet); drives the level and place chips. */
  profile: profile.Profile | null;
  /** A saved view (or the default filter, id null) the user asked to open; a new object per request. */
  viewRequest: { filter: model.JobFilter; id: number | null } | null;
  /** The saved view currently applied, to offer "update" when the filter drifts. */
  activeView: model.SavedSearch | null;
  /** A job to jump to (command palette); a new object per request. */
  focusJob: { id: number; title: string; userState: model.UserState } | null;
  onViewSaved: (v: model.SavedSearch) => void;
  /** Open the application package of a job. */
  onPrepare: (jobId: number) => void;
  /** Bumped when an application changed a job state elsewhere. */
  refreshKey: number;
}

export function InboxPage({ progress, pipeline, matching, active, onOpenProfile, profile: userProfile, viewRequest, activeView, focusJob, onViewSaved, onPrepare, refreshKey }: Props) {
  const [fit, setFit] = useState(readFitPref);
  const fitRef = useRef(fit);
  fitRef.current = fit;
  const prefsRef = useRef<profile.Profile | null>(null);
  const t = useT();
  // Chip labels are translated, so they are computed at render time (not memoised) to follow a language switch.
  const levelChips = levelChipsFor(userProfile);
  const placeChips = placeChipsFor(userProfile);
  // Until the profile is read the preset only hides senior postings; the rest is applied once it loads.
  const [filter, setFilter] = useState<model.JobFilter>(() => (readFitPref() ? ({ ...defaultFilter(), hideSenior: true } as model.JobFilter) : defaultFilter()));
  // What "no filters" means right now: the fit preset when "Bana uygun" is on.
  const baseline = useCallback((): model.JobFilter => (fitRef.current ? ({ ...defaultFilter(), ...fitFields(prefsRef.current) } as model.JobFilter) : defaultFilter()), []);
  const [query, setQuery] = useState("");
  // The filter a jump to one job replaced; back in place when the user searches or resets.
  const [beforeJump, setBeforeJump] = useState<model.JobFilter | null>(null);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [detailVersion, setDetailVersion] = useState(0);
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<JobListHandle>(null);
  const [saveOpen, setSaveOpen] = useState(false);
  // The facet column can fold away so the detail sheet keeps its width on small windows.
  const [filtersOpen, setFiltersOpen] = useState(() => {
    try {
      const v = localStorage.getItem(FILTERS_KEY);
      // No stored choice yet: open on roomy windows, folded on small ones.
      return v === null ? window.innerWidth >= 1280 : v !== "0";
    } catch {
      return window.innerWidth >= 1280;
    }
  });
  const toggleFilters = () =>
    setFiltersOpen((o) => {
      try {
        localStorage.setItem(FILTERS_KEY, o ? "0" : "1");
      } catch {
        /* storage may be unavailable */
      }
      return !o;
    });
  // The job of the last jump: it stays open even when the list does not reach it.
  const jumped = useRef<number | null>(null);
  const jumping = useRef(false); // the jump is not rendered yet

  // Read the profile preferences once; apply the preset if the filter still is the untouched startup one.
  useEffect(() => {
    let alive = true;
    ProfileService.Get()
      .then(async (p) => {
        if (!alive) return;
        const prof = p?.exists ? (p.profile ?? null) : null;
        prefsRef.current = prof;
        // Warm the Go stage cache before baseline() reads wantedSeniority synchronously.
        if (prof) await deriveStageInfo(prof);
        if (!alive) return;
        if (!fitRef.current) return;
        setFilter((f) => (sameFilter(f, { ...defaultFilter(), hideSenior: true } as model.JobFilter) ? baseline() : f));
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [baseline]);

  // Onboarding and the profile screen change the profile while the inbox stays mounted.
  useEffect(() => {
    if (!userProfile) return;
    const old = baseline();
    prefsRef.current = userProfile;
    if (!fitRef.current) return;
    const next = baseline();
    const startup = { ...defaultFilter(), hideSenior: true } as model.JobFilter;
    const follow = (f: model.JobFilter) => (sameFilter(f, old) || sameFilter(f, startup) ? next : f);
    setFilter(follow);
    setBeforeJump((b) => b && follow(b));
  }, [userProfile, baseline]);

  const setFitMode = (on: boolean) => {
    try {
      localStorage.setItem(FIT_KEY, on ? "1" : "0");
    } catch {
      /* storage may be unavailable */
    }
    fitRef.current = on;
    setFit(on);
    if (beforeJump) setQuery(beforeJump.query);
    setBeforeJump(null);
    setFilter((f) => {
      const next = { ...(beforeJump ?? f) } as Record<string, unknown>;
      const src = (on ? baseline() : defaultFilter()) as unknown as Record<string, unknown>;
      for (const k of fitKeys) next[k] = src[k];
      return next as unknown as model.JobFilter;
    });
  };

  // Changing a filter after a jump keeps the jump's wide filter: it is no longer the preset.
  const keepJump = () => {
    if (!beforeJump) return;
    setBeforeJump(null);
    fitRef.current = false;
    setFit(false);
  };

  const search = (q: string) => {
    if (beforeJump) setFilter({ ...beforeJump, query: q } as model.JobFilter);
    setBeforeJump(null);
    setQuery(q);
  };

  const toggleIn = (key: "levels" | "places", value: string) => {
    keepJump();
    const fits = fitRef.current;
    setFilter((f) => {
      const cur = (f[key] ?? []) as string[];
      let next = cur.includes(value) ? cur.filter((v) => v !== value) : [...cur, value];
      if (key === "places" && (fits || cur.includes("unknown"))) {
        // "unknown" has no chip: it comes and goes with the cities. Left alone it
        // would show nothing but the postings without a city.
        const cities = next.filter((v) => v !== "unknown" && v !== "remote");
        next = [...cities, ...(cities.length ? ["unknown"] : []), ...next.filter((v) => v === "remote")];
      }
      return { ...f, [key]: next } as model.JobFilter;
    });
  };

  useCommand("focus-search", () => {
    searchRef.current?.focus();
    searchRef.current?.select();
  });
  useCommand("save-view", () => setSaveOpen(true));

  // Open a saved view (or reset to the default filter).
  useEffect(() => {
    if (!viewRequest) return;
    let f = normalizeFilter(viewRequest.filter);
    // "Gelen Kutusu" itself (no saved view) opens in the remembered mode.
    const on = viewRequest.id === null && sameFilter(f, defaultFilter()) && readFitPref();
    fitRef.current = on;
    setFit(on);
    if (on) f = baseline();
    setBeforeJump(null);
    setQuery(f.query);
    setFilter(f);
  }, [viewRequest, baseline]);

  const current = useRef(filter);
  current.current = filter;
  // Narrow the list to one job so that it is loaded, and select it.
  const showJob = useCallback((id: number, title: string) => {
    jumped.current = id;
    jumping.current = true;
    // Override every filter that could hide the job: closed, stale, hidden, any user
    // state and suspicious-flagged postings. Callers (Insights, Today, palette)
    // may not know the job's current state, so all states are listed explicitly.
    const f = {
      ...defaultFilter(),
      hideClosed: false,
      hideSuspicious: false,
      hideStale: false,
      query: title,
      states: Object.values(model.UserState).filter((v) => v !== ""),
    };
    setBeforeJump((b) => b ?? current.current);
    setQuery(title);
    setFilter(f as model.JobFilter);
    setSelectedId(id);
  }, []);

  // Jump to a job picked in the palette.
  const hadView = useRef(false);
  useEffect(() => {
    if (!focusJob) return;
    showJob(focusJob.id, focusJob.title);
    if (!hadView.current) return;
    // The jump closed a saved view: the way back leads to the plain inbox.
    const on = readFitPref();
    fitRef.current = on;
    setFit(on);
    setBeforeJump(on ? baseline() : defaultFilter());
  }, [focusJob, showJob, baseline]);
  useEffect(() => {
    hadView.current = activeView !== null;
  }, [activeView]);
  // "Inbox" in the navigation ends the jump.
  const restore = useRef(() => {});
  restore.current = () => {
    if (!beforeJump) return;
    setQuery(beforeJump.query);
    setFilter(beforeJump);
    setBeforeJump(null);
  };
  useCommand("inbox-home", () => restore.current());

  // Debounce free text into the filter.
  useEffect(() => {
    const t = setTimeout(() => setFilter((f) => (f.query === query ? f : ({ ...f, query } as model.JobFilter))), 180);
    return () => clearTimeout(t);
  }, [query]);

  const jobs = useJobs(filter);
  const { items, itemsFilter, reload } = jobs;

  // A package screen changed a job (e.g. "Applied"): refetch list and detail.
  const lastRefresh = useRef(refreshKey);
  useEffect(() => {
    if (lastRefresh.current === refreshKey) return;
    lastRefresh.current = refreshKey;
    reload();
    setDetailVersion((v) => v + 1);
  }, [refreshKey, reload]);

  // The tracker, Today and email replies change jobs too: look again on return.
  const reloadRef = useRef(reload);
  reloadRef.current = reload;
  useEffect(() => {
    if (!active) return;
    reloadRef.current();
    setDetailVersion((v) => v + 1);
  }, [active]);

  // One debounced refetch for all progress feeds (see PROGRESS_DEBOUNCE_MS).
  // `detail` also refreshes the open job: extraction and matching change its
  // fields, a fetch only adds rows to the list.
  const refreshTimer = useRef(0);
  const detailPending = useRef(false);
  const scheduleRefresh = useCallback((detail: boolean) => {
    detailPending.current = detailPending.current || detail;
    clearTimeout(refreshTimer.current);
    refreshTimer.current = window.setTimeout(() => {
      const withDetail = detailPending.current;
      detailPending.current = false;
      reloadRef.current();
      if (withDetail) setDetailVersion((v) => v + 1);
    }, PROGRESS_DEBOUNCE_MS);
  }, []);
  useEffect(() => () => clearTimeout(refreshTimer.current), []);

  // Fetch: new postings appear as companies finish, and the run's end flushes
  // the rest. Every finished company refetches (debounced), not every fifth.
  const lastDone = useRef(0);
  useEffect(() => {
    if (!progress.startedAt) return;
    if (progress.running && progress.done === lastDone.current) return;
    lastDone.current = progress.running ? progress.done : 0;
    scheduleRefresh(false);
  }, [progress.running, progress.done, progress.startedAt, scheduleRefresh]);

  // Extraction results change badges, role categories and details: refetch
  // the list (and the open detail) as items finish and when the queue drains.
  const finished = pipeline.done + pipeline.failed;
  const lastFinished = useRef(0);
  useEffect(() => {
    if (finished === lastFinished.current) return;
    lastFinished.current = finished;
    scheduleRefresh(true);
  }, [finished, scheduleRefresh]);

  // Matching changes scores, badges and the detail's rubric: refetch while a
  // run works and when it ends.
  const matchTick = matching.done + matching.reranked + (matching.active ? 0 : 1);
  const lastMatchTick = useRef(-1);
  useEffect(() => {
    if (lastMatchTick.current === -1) {
      lastMatchTick.current = matchTick;
      return;
    }
    if (matchTick === lastMatchTick.current) return;
    lastMatchTick.current = matchTick;
    scheduleRefresh(true);
  }, [matchTick, scheduleRefresh]);

  // Keep a valid selection: first row by default, or the row that took the
  // place of a job that left the list (hidden / filtered out).
  const lastIndex = useRef(0);
  const listedFilter = useRef(itemsFilter);
  useEffect(() => {
    if (jumping.current) {
      if (selectedId !== jumped.current) return setSelectedId(jumped.current);
      jumping.current = false;
    }
    if (beforeJump && selectedId === jumped.current && !items.some((j) => j.id === selectedId)) return;
    const idx = items.findIndex((j) => j.id === selectedId);
    // Results of another filter start at the top, or at the open job if they have it.
    if (listedFilter.current !== itemsFilter) {
      listedFilter.current = itemsFilter;
      lastIndex.current = 0;
      listRef.current?.scrollToIndex(Math.max(0, idx));
    }
    if (idx >= 0) {
      lastIndex.current = idx;
      return;
    }
    // A background reload must not take the job away under the user's hands.
    if (selectedId !== null && detailInUse()) return;
    if (items.length === 0) {
      setSelectedId(null);
      return;
    }
    const next = items[Math.min(lastIndex.current, items.length - 1)];
    setSelectedId(next.id);
  }, [items, itemsFilter, selectedId, beforeJump]);

  const selectedIndex = useMemo(() => items.findIndex((j) => j.id === selectedId), [items, selectedId]);
  const selected = selectedIndex >= 0 ? items[selectedIndex] : null;

  const setState = useCallback(
    (id: number, state: model.UserState) => {
      JobService.SetUserState(id, state)
        .then(() => {
          // States filter: "" means "everything but hidden".
          const visibleStates = filter.states?.length ? filter.states : null;
          const stays = visibleStates ? visibleStates.includes(state) : state !== "hidden";
          jobs.patch(id, stays ? { userState: state } : null);
          // The counts of the filters and of the saved views follow the list.
          jobs.recount();
          emitCommand("saved-searches-changed");
          setDetailVersion((v) => v + 1);
        })
        .catch((e) => toast(errText(e), "error"));
    },
    [filter.states, jobs],
  );

  // A job was added or edited: the list, the open job and the saved views show it.
  const jobsChanged = () => {
    reload();
    setDetailVersion((v) => v + 1);
    emitCommand("saved-searches-changed");
  };

  const move = useCallback(
    (delta: number) => {
      if (items.length === 0) return;
      const i = Math.max(0, Math.min(items.length - 1, (selectedIndex < 0 ? -1 : selectedIndex) + delta));
      setSelectedId(items[i].id);
      lastIndex.current = i;
      listRef.current?.scrollToIndex(i);
    },
    [items, selectedIndex],
  );

  useEffect(() => {
    if (!active) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      // An open dialog covers the list: its keys must not hide, save or open the job below.
      if (topDialog()) return;
      if (isTyping(e)) {
        if (e.key === "Escape" || (e.key === "Enter" && e.target === searchRef.current)) {
          (e.target as HTMLElement).blur();
        }
        // Arrow keys still move through results while searching.
        if (e.target === searchRef.current && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
          e.preventDefault();
          move(e.key === "ArrowDown" ? 1 : -1);
        }
        return;
      }
      switch (e.key) {
        case "j":
        case "ArrowDown":
          e.preventDefault();
          move(1);
          break;
        case "k":
        case "ArrowUp":
          e.preventDefault();
          move(-1);
          break;
        case "/":
          e.preventDefault();
          searchRef.current?.focus();
          searchRef.current?.select();
          break;
        case "s":
          if (selected) setState(selected.id, selected.userState === "saved" ? model.UserState.StateNew : model.UserState.StateSaved);
          break;
        case "h":
          if (selected) setState(selected.id, selected.userState === "hidden" ? model.UserState.StateNew : model.UserState.StateHidden);
          break;
        case "o":
        case "Enter":
          // Enter on a focused button or link presses that control.
          if (e.key === "Enter" && (e.target as HTMLElement).closest?.("button, a, summary, [role=button]")) break;
          if (selected) JobService.GetJob(selected.id).then((j) => openExternal(j.url));
          break;
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [active, move, selected, setState]);

  const resetFilters = () => {
    setBeforeJump(null);
    setQuery("");
    setFilter(baseline());
  };

  const noFilters = sameFilter(filter, baseline());
  // An empty list under "Fits me" does not mean an empty pool.
  const [poolHasJobs, setPoolHasJobs] = useState(false);
  const askPool = fit && noFilters && jobs.total === 0 && !jobs.loading;
  useEffect(() => {
    if (!askPool) return;
    let alive = true;
    JobService.ListJobs(defaultFilter(), { offset: 0, limit: 1 })
      .then((r) => alive && setPoolHasJobs(r.total > 0))
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [askPool]);
  const viewDrifted = activeView !== null && !sameFilter(filter, activeView.filter);

  const updateView = () => {
    if (!activeView) return;
    SavedSearchService.UpdateFilter(activeView.id, filter)
      .then(() => {
        toast(t("inbox.page.viewUpdated", { name: activeView.name }), "success");
        emitCommand("saved-searches-changed");
      })
      .catch((e) => toast(errText(e), "error"));
  };

  return (
    <div className="flex min-w-0 flex-1">
      {filtersOpen && <FilterPanel filter={filter} facets={jobs.facets} onChange={(f) => { keepJump(); setFilter(f); }} onReset={resetFilters} />}
      <div className="flex w-[clamp(320px,32vw,420px)] shrink-0 flex-col border-r border-grid">
        <div className={cn("flex shrink-0 items-center gap-2 bg-paper px-3", headerClass)} style={dragStyle}>
          <div className="relative flex-1" style={noDragStyle}>
            <Search size={13} className="pointer-events-none absolute top-1/2 left-2 -translate-y-1/2 text-subtle" />
            <Input
              ref={searchRef}
              value={query}
              onChange={(e) => search(e.target.value)}
              placeholder={t("inbox.page.searchPlaceholder")}
              className="pr-7 pl-7"
              spellCheck={false}
            />
            <span className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2">
              <Kbd>/</Kbd>
            </span>
          </div>
          <div className="flex shrink-0 items-center gap-1" style={noDragStyle}>
            {viewDrifted && (
              <Button size="sm" variant="outline" onClick={updateView} title={t("inbox.page.updateViewTitle")}>
                <BookmarkCheck size={12} />
                {t("inbox.page.updateView")}
              </Button>
            )}
            <Button size="icon" variant="ghost" className="h-7 w-7" onClick={() => setSaveOpen(true)} title={t("inbox.page.saveViewTitle")} aria-label={t("inbox.page.saveViewAria")}>
              <Bookmark size={14} />
            </Button>
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1.5 bg-paper px-3 pb-1.5">
          <div role="group" aria-label={t("inbox.page.scopeAria")} className="flex shrink-0 overflow-hidden rounded-sm border border-grid-strong/70">
            {[
              { on: true, label: t("inbox.page.fit"), title: t("inbox.page.fitTitle") },
              { on: false, label: t("inbox.page.all"), title: t("inbox.page.allTitle") },
            ].map((o) => (
              <button
                key={o.label}
                type="button"
                aria-pressed={!beforeJump && fit === o.on}
                title={o.title}
                onClick={() => (beforeJump || fit !== o.on) && setFitMode(o.on)}
                className={cn("h-6 cursor-default px-2.5 text-[12px] font-semibold", !beforeJump && fit === o.on ? "bg-lacivert text-accent-fg" : "text-muted hover:bg-hover hover:text-ink")}
              >
                {o.label}
              </button>
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-1" role="group" aria-label={t("inbox.page.levelAria")}>
            {levelChips.map((c) => (
              <Chip key={c.value} on={(filter.levels ?? []).includes(c.value)} onClick={() => toggleIn("levels", c.value)}>
                {c.label}
              </Chip>
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-1" role="group" aria-label={t("inbox.page.placeAria")}>
            {placeChips.map((c) => (
              <Chip key={c.value} on={(filter.places ?? []).includes(c.value)} onClick={() => toggleIn("places", c.value)}>
                {c.label}
              </Chip>
            ))}
          </div>
        </div>
        <div className="flex h-9 shrink-0 items-center gap-2 bg-paper px-3 text-[12px] text-muted">
          <Button size="sm" variant="ghost" active={filtersOpen} onClick={toggleFilters} aria-pressed={filtersOpen} title={filtersOpen ? t("inbox.page.filtersHide") : t("inbox.page.filtersShow")}>
            <SlidersHorizontal size={12} />
            {t("inbox.page.filters")}
            {!noFilters && <span aria-label={t("inbox.page.filtersActive")} className="h-1.5 w-1.5 rounded-full bg-lacivert" />}
          </Button>
          <span className="flex flex-1 items-center gap-1.5">
            {jobs.loading && <Loader2 size={12} className="animate-spin" />}
            {tRich("inbox.page.count", { count: <span className="font-semibold text-ink">{fmtNumber(jobs.total)}</span> }, jobs.total)}
          </span>
          <Select
            className="w-[150px]"
            value={filter.sort || "newest"}
            onValueChange={(v) => {
              keepJump();
              setFilter({ ...filter, sort: v } as model.JobFilter);
            }}
            options={[
              { value: "newest", label: t("inbox.page.sortNewest") },
              { value: "first_seen", label: t("inbox.page.sortFirstSeen") },
              { value: "match", label: t("inbox.page.sortMatch") },
            ]}
          />
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-1 border-y border-grid bg-paper px-2 py-1.5">
          <ExtractBar
            filter={filter}
            selectedId={selectedId}
            onQueued={jobsChanged}
            onAdded={(id, title) => {
              showJob(id, title);
              jobsChanged();
            }}
          />
          <MatchBar
            filter={filter}
            setFilter={(f) => {
              keepJump();
              setFilter(f);
            }}
            progress={matching}
            active={active}
            profile={userProfile}
            selectedId={selectedId}
            onOpenProfile={onOpenProfile}
            onChanged={jobsChanged}
          />
        </div>
        {jobs.error && <div className="border-b border-grid px-3 py-2 text-[13px] text-risk selectable">{t("inbox.page.loadError", { error: jobs.error })}</div>}
        {items.length === 0 && !jobs.loading ? (
          progress.running ? (
            <EmptyState icon={<Loader2 size={20} className="animate-spin" />} title={t("inbox.page.fetchingTitle")} hint={t("inbox.page.fetchingHint")} />
          ) : askPool && poolHasJobs ? (
            <EmptyState icon={<SearchX size={22} />} title={t("inbox.page.noMatchTitle")} hint={t("inbox.page.noMatchHint")}>
              <Button variant="outline" onClick={() => setFitMode(false)}>
                {t("inbox.page.all")}
              </Button>
            </EmptyState>
          ) : noFilters && jobs.total === 0 ? (
            <EmptyState icon={<InboxIcon size={22} />} title={t("inbox.page.emptyTitle")} hint={t("inbox.page.emptyHint")}>
              <Button variant="primary" onClick={() => SourceService.FetchAll().catch((e) => toast(errText(e), "error"))}>
                {t("inbox.page.fetchAll")}
              </Button>
              <Button variant="outline" onClick={() => emitCommand("add-url")}>
                {t("inbox.extract.addUrl")}
              </Button>
            </EmptyState>
          ) : (
            <EmptyState icon={<SearchX size={22} />} title={t("inbox.page.noMatchTitle")} hint={t("inbox.page.noMatchHint")}>
              <Button variant="outline" onClick={resetFilters}>
                {t("inbox.page.clearFilters")}
              </Button>
            </EmptyState>
          )
        ) : (
          <JobList
            ref={listRef}
            items={items}
            total={jobs.total}
            selectedId={selectedId}
            onSelect={setSelectedId}
            onEndReached={jobs.loadMore}
          />
        )}
      </div>
      <NameDialog
        open={saveOpen}
        title={t("inbox.page.saveDialogTitle")}
        initial=""
        submitLabel={t("common.save")}
        hint={t("inbox.page.saveDialogHint")}
        onClose={() => setSaveOpen(false)}
        onSubmit={async (name) => {
          const v = await SavedSearchService.Create(name, filter);
          emitCommand("saved-searches-changed");
          onViewSaved(v);
          toast(t("inbox.page.viewSaved", { name: v.name }), "success");
        }}
      />
      <JobDetail active={active} jobId={selectedId} version={detailVersion} onSetState={setState} onPrepare={onPrepare} onMatched={jobsChanged} />
    </div>
  );
}
