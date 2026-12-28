import { useEffect, useRef } from "react";
import type { model } from "./api";
import { toast } from "./toast";
import { t } from "../i18n";

/**
 * Turns the end of background jobs into toasts, so a finished fetch,
 * extraction or matching run is noticed even when the user is on another
 * screen. Only a running → idle transition seen by this hook fires: the
 * initial snapshot (a run that ended before the window opened) stays quiet.
 */
export function useBackgroundToasts(fetch: model.FetchProgress, pipeline: model.PipelineProgress, matching: model.MatchProgress): void {
  const wasFetching = useRef<boolean | null>(null);
  const wasExtracting = useRef<boolean | null>(null);
  const wasMatching = useRef<boolean | null>(null);

  useEffect(() => {
    const prev = wasFetching.current;
    wasFetching.current = fetch.running;
    if (prev === true && !fetch.running) {
      const text = t("common.toast.fetchDone", { count: fetch.newJobs });
      const failed = fetch.failed > 0 ? t("common.toast.fetchFailedSources", { count: fetch.failed }) : "";
      toast(text + failed, fetch.failed > 0 ? "error" : "success");
    }
  }, [fetch.running, fetch.failed, fetch.newJobs]);

  useEffect(() => {
    const prev = wasExtracting.current;
    wasExtracting.current = pipeline.active;
    if (prev === true && !pipeline.active && (pipeline.total > 0 || pipeline.stopped)) {
      const failed = pipeline.failed > 0 ? t("common.toast.errorsSuffix", { count: pipeline.failed }) : "";
      toast(t(pipeline.stopped ? "common.toast.extractStopped" : "common.toast.extractDone", { count: pipeline.done }) + failed, pipeline.failed > 0 ? "error" : "success");
    }
  }, [pipeline.active, pipeline.total, pipeline.done, pipeline.failed, pipeline.stopped]);

  useEffect(() => {
    const prev = wasMatching.current;
    wasMatching.current = matching.active;
    if (prev === true && !matching.active) {
      // The summary is built in Go (wave 2 localises it); fall back to our own text.
      const text = matching.summary || t("common.toast.matchDone");
      // "2 errors" alone does not say what to do (no provider chosen, wrong key).
      const why = matching.failed > 0 && matching.lastError && !text.includes(matching.lastError) ? `: ${matching.lastError}` : "";
      toast(text + why, matching.failed > 0 ? "error" : "success");
    }
  }, [matching.active, matching.summary, matching.failed, matching.lastError]);
}
