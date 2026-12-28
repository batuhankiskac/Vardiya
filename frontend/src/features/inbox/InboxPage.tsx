import { useCallback, useEffect, useRef, useState } from "react";
import { JobService, SavedSearchService, model, type profile } from "../../lib/api";
import { FilterPanel } from "./FilterPanel";
import { JobList, type JobListHandle } from "./JobList";
import { JobDetail } from "./JobDetail";
import { useJobs } from "./useJobs";
import { ExtractBar } from "./ExtractBar";
import { MatchBar } from "./MatchBar";
import { NameDialog } from "../saved/ViewDialogs";
import { sameFilter } from "../saved/viewFilter";
import { emitCommand, useCommand } from "../../lib/commands";
import { errText } from "../../lib/errors";
import { inJobOrder } from "../../lib/jobQueue";
import { toast } from "../../lib/toast";
import { useT } from "../../i18n";
import { levelChipsFor, placeChipsFor } from "./fitPreset";
import { useInboxFilter } from "./useInboxFilter";
import { useFiltersOpen } from "./useFiltersOpen";
import { useInboxRefresh } from "./useInboxRefresh";
import { useInboxSelection } from "./useInboxSelection";
import { useInboxKeys } from "./useInboxKeys";
import { usePoolHasJobs } from "./usePoolHasJobs";
import { SearchHeader } from "./SearchHeader";
import { QuickFilters } from "./QuickFilters";
import { ListToolbar } from "./ListToolbar";
import { InboxEmptyState } from "./InboxEmptyState";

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
  onViewDrift: (drifted: boolean) => void;
  /** A job to jump to (command palette); a new object per request. */
  focusJob: { id: number; title: string; userState: model.UserState } | null;
  /** Show a job added here; like every jump it leaves the saved view. */
  onOpenAdded: (id: number, title: string) => void;
  onViewSaved: (v: model.SavedSearch) => void;
  /** Open the application package of a job. */
  onPrepare: (jobId: number) => void;
  /** Bumped when an application changed a job state elsewhere. */
  refreshKey: number;
}

export function InboxPage({ progress, pipeline, matching, active, onOpenProfile, profile: userProfile, viewRequest, activeView, onViewDrift, focusJob, onOpenAdded, onViewSaved, onPrepare, refreshKey }: Props) {
  const t = useT();
  // Chip labels are translated, so they are computed at render time (not memoised) to follow a language switch.
  const levelChips = levelChipsFor(userProfile);
  const placeChips = placeChipsFor(userProfile);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [detailVersion, setDetailVersion] = useState(0);
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<JobListHandle>(null);
  const [saveOpen, setSaveOpen] = useState(false);
  const [filtersOpen, toggleFilters] = useFiltersOpen();
  // The job of the last jump: it stays open even when the list does not reach it.
  const jumped = useRef<number | null>(null);
  const jumping = useRef(false); // the jump is not rendered yet

  const { fit, filter, setFilter, query, beforeJump, setBeforeJump, setQuery, baseline, setFitMode, keepJump, search, toggleIn } = useInboxFilter({
    userProfile,
    viewRequest,
    activeView,
    focusJob,
    setSelectedId,
    jumped,
    jumping,
  });

  useCommand("focus-search", () => {
    searchRef.current?.focus();
    searchRef.current?.select();
  });
  useCommand("save-view", () => setSaveOpen(true));

  const jobs = useJobs(filter, selectedId);
  const { items, itemsFilter, reload } = jobs;

  useInboxRefresh({ reload, refreshKey, active, progress, pipeline, matching, setDetailVersion });

  const { selected, move } = useInboxSelection({ items, itemsFilter, selectedId, setSelectedId, beforeJump, jumped, jumping, listRef });

  // The filter may have changed when a state is stored at last.
  const shownFilter = useRef(filter);
  shownFilter.current = filter;

  // The last change asked for of a job, while it is being stored.
  const pending = useRef(new Map<number, { asked: model.UserState | null; done: Promise<model.UserState | void> }>());
  const setState = useCallback(
    (id: number, asked: model.UserState | null) => {
      const before = pending.current.get(id);
      const pressed = shownFilter.current;
      const { StateNew: fresh, StateSaved: saved } = model.UserState;
      const set = async () => {
        let want = asked;
        // The row still shows the old state: the same key again takes back what the
        // first one did. An application stays one.
        const was = before?.asked === asked && (asked === saved || asked === fresh) ? await before.done : undefined;
        if (was) {
          if (was !== saved && was !== fresh) return was;
          want = was === saved ? fresh : saved;
        }
        if (want === null) return JobService.Unhide(id);
        if (want === saved) {
          // An application stays one, also when it was hidden meanwhile.
          const now = await JobService.Unhide(id);
          if (now !== fresh) return now;
        }
        await JobService.SetUserState(id, want);
        return want;
      };
      // One after the other: saving is two calls, and hiding must not land between them.
      const done = inJobOrder(id, set);
      const entry = { asked, done: done.catch(() => {}) };
      pending.current.set(id, entry);
      done
        .finally(() => pending.current.get(id) === entry && pending.current.delete(id))
        .then((state) => {
          // States filter: "" means "everything but hidden".
          const { states } = shownFilter.current;
          const visibleStates = states?.length ? states : null;
          const stays = visibleStates ? visibleStates.includes(state) : state !== "hidden";
          jobs.patch(id, stays ? { userState: state } : null);
          // The list of another filter was read before the state was stored: the job may belong in it.
          if (stays && shownFilter.current !== pressed) jobs.reload();
          // The counts of the filters and of the saved views follow the list.
          jobs.recount();
          emitCommand("saved-searches-changed");
          setDetailVersion((v) => v + 1);
        })
        .catch((e) => toast(errText(e), "error"));
    },
    [jobs],
  );

  // A job was added or edited: the list, the open job and the saved views show it.
  const jobsChanged = () => {
    reload();
    setDetailVersion((v) => v + 1);
    emitCommand("saved-searches-changed");
  };

  useInboxKeys({ active, move, selected, setState, searchRef });

  const resetFilters = () => {
    setBeforeJump(null);
    setQuery("");
    setFilter(baseline());
  };

  const noFilters = sameFilter(filter, baseline());
  // An empty list under "Fits me" does not mean an empty pool.
  const askPool = fit && noFilters && jobs.total === 0 && !jobs.loading;
  const poolHasJobs = usePoolHasJobs(askPool);
  const viewDrifted = activeView !== null && !sameFilter(filter, activeView.filter);
  // Sorted another way it still shows the same jobs.
  const otherJobs = activeView !== null && !sameFilter({ ...filter, sort: activeView.filter.sort }, activeView.filter);
  useEffect(() => onViewDrift(otherJobs), [otherJobs, onViewDrift]);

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
        <SearchHeader
          searchRef={searchRef}
          query={query}
          onSearch={search}
          viewDrifted={viewDrifted}
          onUpdateView={updateView}
          onSaveView={() => setSaveOpen(true)}
        />
        <QuickFilters
          filter={filter}
          fit={fit}
          jumpedAway={!!beforeJump}
          onFitMode={setFitMode}
          levelChips={levelChips}
          placeChips={placeChips}
          onToggle={toggleIn}
        />
        <ListToolbar
          filtersOpen={filtersOpen}
          onToggleFilters={toggleFilters}
          noFilters={noFilters}
          loading={jobs.loading}
          total={jobs.total}
          sort={filter.sort}
          onSort={(v) => {
            keepJump();
            setFilter({ ...filter, sort: v } as model.JobFilter);
          }}
        />
        <div className="flex shrink-0 flex-wrap items-center gap-1 border-y border-grid bg-paper px-2 py-1.5">
          <ExtractBar
            filter={filter}
            selectedId={selectedId}
            onQueued={jobsChanged}
            onAdded={(id, title) => {
              onOpenAdded(id, title);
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
          <InboxEmptyState
            fetching={progress.running}
            hiddenByFit={askPool && poolHasJobs}
            poolEmpty={noFilters && jobs.total === 0}
            onShowAll={() => setFitMode(false)}
            onClearFilters={resetFilters}
          />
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
