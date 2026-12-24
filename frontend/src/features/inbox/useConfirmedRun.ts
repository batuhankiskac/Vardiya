import { useCallback, useEffect, useRef, useState } from "react";
import type { model } from "../../lib/api";
import { errText } from "../../lib/errors";

/**
 * How long a bar's message line stays before it clears. One value for both
 * inbox bars — the old per-bar values (ExtractBar 6000, MatchBar 7000) had no
 * justification; the longer window wins because report() also carries error
 * text, which should stay readable.
 */
const REPORT_MS = 7000;

/**
 * The shared "count → confirm → run" flow of the inbox action bars
 * (ExtractBar, MatchBar):
 *
 * - `confirm` holds what the user is asked to confirm; it belongs to the
 *   filter it was counted for, so a filter change drops it and a late count
 *   answer of an older filter is discarded (the filterRef guard).
 * - `busy` covers the count and the run.
 * - `report` shows a message line that clears itself after REPORT_MS.
 *
 * `askCount` runs the count under the busy flag and hands the answer to
 * `onCount` only while the filter is unchanged; `track` runs an action under
 * the busy flag and routes its error to the message line.
 */
export function useConfirmedRun<C>(filter: model.JobFilter) {
  const [confirm, setConfirm] = useState<C | null>(null);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  // The confirmed count belongs to the filter it was asked for.
  useEffect(() => setConfirm(null), [filter]);
  const filterRef = useRef(filter);
  filterRef.current = filter;

  const timer = useRef(0);
  useEffect(() => () => clearTimeout(timer.current), []);
  const report = useCallback((text: string) => {
    setMsg(text);
    clearTimeout(timer.current); // of the message before
    timer.current = window.setTimeout(() => setMsg(""), REPORT_MS);
  }, []);

  const askCount = useCallback(
    (count: () => Promise<number>, onCount: (n: number) => void) => {
      setBusy(true);
      const asked = filterRef.current;
      count()
        .then((n) => {
          if (filterRef.current !== asked) return; // counted for an older filter
          onCount(n);
        })
        .catch((e) => report(errText(e)))
        .finally(() => setBusy(false));
    },
    [report],
  );

  const track = useCallback(
    (fn: () => Promise<void>) => {
      setBusy(true);
      fn()
        .catch((e) => report(errText(e)))
        .finally(() => setBusy(false));
    },
    [report],
  );

  return { confirm, setConfirm, busy, msg, report, askCount, track };
}
