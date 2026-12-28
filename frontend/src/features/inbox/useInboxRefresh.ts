import { useCallback, useEffect, useRef, type Dispatch, type SetStateAction } from "react";
import type { model } from "../../lib/api";

/**
 * Coalescing window for progress-driven refetches. The progress events are
 * emitted after the backend committed the writes they report (collect emits
 * after fetchOne's store writes, the pipeline's publish reads the committed
 * queue counts, match publishes after SaveMatch + CompleteItem), so this delay
 * no longer covers an emit/commit race: it only merges bursts of events from
 * concurrent workers into one refetch.
 */
const PROGRESS_DEBOUNCE_MS = 250;

interface Args {
  reload: () => void;
  refreshKey: number;
  active: boolean;
  progress: model.FetchProgress;
  pipeline: model.PipelineProgress;
  matching: model.MatchProgress;
  /** Bumping it makes the open job's detail refetch. */
  setDetailVersion: Dispatch<SetStateAction<number>>;
}

/** Refetches the list (and the open detail) when jobs change elsewhere. */
export function useInboxRefresh({ reload, refreshKey, active, progress, pipeline, matching, setDetailVersion }: Args) {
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
  // fields, and so does a fetch, which reads it once at its end.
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
    scheduleRefresh(!progress.running); // it may have renamed, rewritten or closed the open job
  }, [progress.running, progress.done, progress.startedAt, scheduleRefresh]);

  // Extraction results change badges, role categories and details: refetch
  // the list (and the open detail) as items finish and when the queue drains.
  // So do a stop and a failed try that waits for the next one.
  const finished = `${pipeline.done + pipeline.failed} ${pipeline.active} ${pipeline.retrying} ${pipeline.stoppable > 0}`;
  const lastFinished = useRef("0 false 0 false");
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
}
