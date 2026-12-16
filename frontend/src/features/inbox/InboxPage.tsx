import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Search, Loader2 } from "lucide-react";
import { JobService, model } from "../../lib/api";
import { Input } from "../../components/ui/input";
import { Kbd } from "../../components/ui/kbd";
import { Select } from "../../components/ui/select";
import { Separator } from "../../components/ui/separator";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { cn } from "../../lib/cn";
import { FilterPanel } from "./FilterPanel";
import { JobList, type JobListHandle } from "./JobList";
import { JobDetail, openExternal } from "./JobDetail";
import { useJobs } from "./useJobs";
import { ExtractBar } from "./ExtractBar";
import { MatchBar } from "./MatchBar";

// Bindings are generated as interfaces (wails3 build passes -i), so values
// are plain objects and Go nil slices arrive as null.
const defaultFilter = (): model.JobFilter => ({
  types: [],
  remote: [],
  cities: [],
  countries: [],
  companies: [],
  sources: [],
  states: [],
  roleCategories: [],
  query: "",
  hideClosed: true,
  sort: "newest",
  minScore: 0,
  hideFilteredOut: false,
});

function isTyping(e: KeyboardEvent): boolean {
  const t = e.target as HTMLElement | null;
  return !!t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable);
}

interface Props {
  progress: model.FetchProgress;
  pipeline: model.PipelineProgress;
  matching: model.MatchProgress;
  active: boolean;
  onOpenProfile: () => void;
  /** Open the application package of a job. */
  onPrepare: (jobId: number) => void;
  /** Bumped when an application changed a job state elsewhere. */
  refreshKey: number;
}

export function InboxPage({ progress, pipeline, matching, active, onOpenProfile, onPrepare, refreshKey }: Props) {
  const [filter, setFilter] = useState<model.JobFilter>(defaultFilter);
  const [query, setQuery] = useState("");
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [detailVersion, setDetailVersion] = useState(0);
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<JobListHandle>(null);

  // Debounce free text into the filter.
  useEffect(() => {
    const t = setTimeout(() => setFilter((f) => (f.query === query ? f : ({ ...f, query } as model.JobFilter))), 180);
    return () => clearTimeout(t);
  }, [query]);

  const jobs = useJobs(filter);
  const { items, reload } = jobs;

  // A package screen changed a job (e.g. "Başvuruldu"): refetch list and detail.
  const lastRefresh = useRef(refreshKey);
  useEffect(() => {
    if (lastRefresh.current === refreshKey) return;
    lastRefresh.current = refreshKey;
    reload();
    setDetailVersion((v) => v + 1);
  }, [refreshKey, reload]);

  // Refresh when a fetch run finishes, and every few companies while it runs
  // so new postings show up without waiting for the whole run.
  const lastDone = useRef(0);
  useEffect(() => {
    if (!progress.startedAt) return;
    if (!progress.running || progress.done - lastDone.current >= 5) {
      lastDone.current = progress.running ? progress.done : 0;
      reload();
    }
  }, [progress.running, progress.done, progress.startedAt, reload]);

  // Extraction results change badges, role categories and details: refetch
  // the list (and the open detail) as items finish and when the queue drains.
  const finished = pipeline.done + pipeline.failed;
  const lastFinished = useRef(0);
  useEffect(() => {
    if (finished === lastFinished.current) return;
    lastFinished.current = finished;
    const t = setTimeout(() => {
      reload();
      setDetailVersion((v) => v + 1);
    }, 400);
    return () => clearTimeout(t);
  }, [finished, pipeline.active, reload]);

  // Matching changes scores, badges and the detail's rubric: refetch while a
  // run works (every few jobs) and when it ends.
  const matchTick = matching.done + matching.reranked + (matching.active ? 0 : 1);
  const lastMatchTick = useRef(-1);
  useEffect(() => {
    if (lastMatchTick.current === -1) {
      lastMatchTick.current = matchTick;
      return;
    }
    if (matchTick === lastMatchTick.current) return;
    lastMatchTick.current = matchTick;
    const t = setTimeout(() => {
      reload();
      setDetailVersion((v) => v + 1);
    }, 500);
    return () => clearTimeout(t);
  }, [matchTick, reload]);

  // Keep a valid selection: first row by default, or the row that took the
  // place of a job that left the list (hidden / filtered out).
  const lastIndex = useRef(0);
  useEffect(() => {
    if (items.length === 0) {
      setSelectedId(null);
      return;
    }
    const idx = items.findIndex((j) => j.id === selectedId);
    if (idx >= 0) {
      lastIndex.current = idx;
      return;
    }
    const next = items[Math.min(lastIndex.current, items.length - 1)];
    setSelectedId(next.id);
  }, [items, selectedId]);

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
          setDetailVersion((v) => v + 1);
        })
        .catch((e) => console.error(e));
    },
    [filter.states, jobs],
  );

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
          if (selected) JobService.GetJob(selected.id).then((j) => openExternal(j.url));
          break;
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [active, move, selected, setState]);

  const resetFilters = () => {
    setQuery("");
    setFilter(defaultFilter());
  };

  const emptyText = progress.running
    ? "İlanlar çekiliyor…"
    : filter.query || jobs.total === 0
      ? "Bu filtrelerle eşleşen ilan yok"
      : "";

  return (
    <div className="flex min-w-0 flex-1">
      <FilterPanel filter={filter} facets={jobs.facets} onChange={setFilter} onReset={resetFilters} />
      <div className="flex w-[400px] shrink-0 flex-col border-r border-border">
        <div className={cn("flex shrink-0 items-center gap-2 px-3", headerClass)} style={dragStyle}>
          <div className="relative flex-1" style={noDragStyle}>
            <Search size={13} className="pointer-events-none absolute top-1/2 left-2 -translate-y-1/2 text-subtle" />
            <Input
              ref={searchRef}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Ara: başlık, şirket, konum, açıklama"
              className="pr-7 pl-7"
              spellCheck={false}
            />
            <span className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2">
              <Kbd>/</Kbd>
            </span>
          </div>
        </div>
        <div className="flex h-8 shrink-0 items-center justify-between px-3 text-[12px] text-muted">
          <span className="flex items-center gap-1.5 tabular-nums">
            {jobs.loading && <Loader2 size={12} className="animate-spin" />}
            {jobs.total.toLocaleString("tr-TR")} ilan
          </span>
          <Select
            className="w-[150px]"
            value={filter.sort || "newest"}
            onValueChange={(v) => setFilter({ ...filter, sort: v } as model.JobFilter)}
            options={[
              { value: "newest", label: "En yeni yayın" },
              { value: "first_seen", label: "Son eklenen" },
              { value: "match", label: "Uygunluk" },
            ]}
          />
        </div>
        <Separator />
        <ExtractBar
          filter={filter}
          selectedId={selectedId}
          onQueued={() => {
            reload();
            setDetailVersion((v) => v + 1);
          }}
          onAdded={(id) => {
            setFilter((f) => ({ ...f, sources: [], query: "" }) as model.JobFilter);
            setQuery("");
            setSelectedId(id);
            reload();
          }}
        />
        <MatchBar
          filter={filter}
          setFilter={setFilter}
          progress={matching}
          selectedId={selectedId}
          onOpenProfile={onOpenProfile}
          onChanged={() => {
            reload();
            setDetailVersion((v) => v + 1);
          }}
        />
        {jobs.error && <div className="px-3 py-2 text-[12px] text-danger">{jobs.error}</div>}
        {items.length === 0 && !jobs.loading ? (
          <div className="flex flex-1 items-center justify-center px-6 text-center text-[13px] text-subtle">{emptyText}</div>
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
      <JobDetail jobId={selectedId} version={detailVersion} onSetState={setState} onPrepare={onPrepare} onMatched={() => { reload(); setDetailVersion((v) => v + 1); }} />
    </div>
  );
}
