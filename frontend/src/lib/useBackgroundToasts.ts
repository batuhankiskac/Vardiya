import { useEffect, useRef } from "react";
import type { model } from "./api";
import { toast } from "./toast";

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
      const failed = fetch.failed > 0 ? `, ${fetch.failed} kaynakta hata` : "";
      toast(`Çekme bitti: ${fetch.newJobs.toLocaleString("tr-TR")} yeni ilan${failed}`, fetch.failed > 0 ? "error" : "success");
    }
  }, [fetch.running, fetch.failed, fetch.newJobs]);

  useEffect(() => {
    const prev = wasExtracting.current;
    wasExtracting.current = pipeline.active;
    if (prev === true && !pipeline.active && pipeline.total > 0) {
      const failed = pipeline.failed > 0 ? `, ${pipeline.failed} hata` : "";
      toast(`Ayrıştırma bitti: ${pipeline.done} ilan${failed}`, pipeline.failed > 0 ? "error" : "success");
    }
  }, [pipeline.active, pipeline.total, pipeline.done, pipeline.failed]);

  useEffect(() => {
    const prev = wasMatching.current;
    wasMatching.current = matching.active;
    if (prev === true && !matching.active) {
      const text = matching.summary || "Eşleştirme bitti";
      toast(text, matching.failed > 0 ? "error" : "success");
    }
  }, [matching.active, matching.summary, matching.failed]);
}
