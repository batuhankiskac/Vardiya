import { useCallback, useMemo, useRef } from "react";

/**
 * Sequence guard for async work: only the latest request may apply its result.
 *
 *     const { begin, current, invalidate, version } = useLatestRequest();
 *     const isLatest = begin();                       // claims the next turn
 *     promise.then((r) => isLatest() && apply(r))
 *       .catch((e) => isLatest() && showError(e));
 *     invalidate();                                   // close/unmount: no
 *                                                     // in-flight answer applies
 *
 * - `begin()` claims the next turn and returns a guard that answers whether
 *   this request is still the latest (no newer request started, nothing
 *   invalidated the turn meanwhile).
 * - `current()` guards a request that piggybacks on the present turn without
 *   claiming it (a "load more" next to a reload).
 * - `invalidate()` ends the present turn, so every in-flight guard goes stale.
 * - `version()` exposes the raw turn number for revision bookkeeping across
 *   async boundaries (TrackingBox counts edits with it: an edit invalidates
 *   in-flight loads, and a save compares the turn it started at).
 *
 * The returned object is stable across renders, so it is safe in dep arrays.
 */
export function useLatestRequest() {
  const seq = useRef(0);
  const begin = useCallback(() => {
    const my = ++seq.current;
    return () => my === seq.current;
  }, []);
  const current = useCallback(() => {
    const my = seq.current;
    return () => my === seq.current;
  }, []);
  const invalidate = useCallback(() => {
    seq.current++;
  }, []);
  const version = useCallback(() => seq.current, []);
  return useMemo(() => ({ begin, current, invalidate, version }), [begin, current, invalidate, version]);
}
