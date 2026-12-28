import { useEffect, useState } from "react";
import { AlertCircle, Loader2, Sparkles } from "lucide-react";
import { PipelineService, type model } from "../lib/api";
import { errText } from "../lib/errors";
import { toast } from "../lib/toast";
import { useT } from "../i18n";

interface Props {
  fetch: model.FetchProgress;
  pipeline: model.PipelineProgress;
  matching: model.MatchProgress;
}

/** Bottom bar: collection progress and the extraction queue. */
export function StatusBar({ fetch, pipeline, matching }: Props) {
  const t = useT();
  const finished = pipeline.done + pipeline.failed;
  // The "finished" message is a notification, not a state: it fades to the idle line ~8 s after the job ends.
  // Errors (failed > 0) are never faded; they stay until the next run replaces them.
  const [faded, setFaded] = useState(false);
  useEffect(() => {
    setFaded(false);
    if (pipeline.active || pipeline.total === 0) return;
    const t = window.setTimeout(() => setFaded(true), 8000);
    return () => window.clearTimeout(t);
  }, [pipeline.active, pipeline.total, pipeline.done, pipeline.failed]);
  const showDone = !pipeline.active && pipeline.total > 0 && (!faded || pipeline.failed > 0);
  return (
    <footer className="flex h-6 shrink-0 items-center gap-5 border-t border-grid bg-paper px-3 text-[12px] text-muted">
      {fetch.running && (
        <span className="flex items-center gap-1.5">
          <Loader2 size={11} className="animate-spin" />
          {fetch.current === "youthall"
            ? t("components.status.fetchingYouthall", { done: fetch.done, total: fetch.total || "?" })
            : t("components.status.fetching", { done: fetch.done, total: fetch.total })}
        </span>
      )}
      {pipeline.active ? (
        <span className="flex min-w-0 items-center gap-1.5" title={pipeline.current}>
          <Sparkles size={11} className="shrink-0 text-lacivert" />
          <span>{t("components.status.extracting", { done: finished, total: pipeline.total })}</span>
          {pipeline.failed > 0 && <span className="text-danger">{t("components.status.errors", { count: pipeline.failed })}</span>}
          {pipeline.current && <span className="max-w-[320px] truncate text-subtle">{pipeline.current}</span>}
          {pipeline.stoppable > 0 && (
            <button
              type="button"
              className="shrink-0 cursor-default rounded-sm px-1 font-semibold text-lacivert hover:underline"
              onClick={() => PipelineService.Cancel().catch((e) => toast(errText(e), "error"))}
              aria-label={t("components.status.stopExtractAria")}
            >
              {t("components.status.stop")}
            </button>
          )}
        </span>
      ) : (
        showDone && (
          <span className="flex items-center gap-1.5">
            <Sparkles size={11} className="text-subtle" />
            {t(pipeline.stopped ? "components.status.extractStopped" : "components.status.extractDone", { done: pipeline.done })}
            {pipeline.failed > 0 && <span className="ml-1.5 text-danger">{t("components.status.errors", { count: pipeline.failed })}</span>}
          </span>
        )
      )}
      {matching.active && (
        <span className="flex min-w-0 items-center gap-1.5" title={matching.current}>
          <Loader2 size={11} className="animate-spin" />
          <span>
            {matching.phase === "rerank" ? t("components.status.scoring", { done: matching.reranked, total: matching.toRerank }) : t("components.status.matching")}
          </span>
          {matching.failed > 0 && <span className="text-danger">{t("components.status.errors", { count: matching.failed })}</span>}
          {matching.current && <span className="max-w-[320px] truncate text-subtle">{matching.current}</span>}
        </span>
      )}
      {!fetch.running && !pipeline.active && !matching.active && !showDone && <span className="text-subtle">{t("components.status.ready")}</span>}
      {pipeline.lastError && (pipeline.failed > 0 || pipeline.retrying > 0) && (
        <span className="flex min-w-0 items-center gap-1 text-danger" title={pipeline.lastError}>
          <AlertCircle size={11} className="shrink-0" />
          <span className="truncate">{pipeline.retrying > 0 ? t("components.status.retrying", { error: pipeline.lastError }) : pipeline.lastError}</span>
        </span>
      )}
    </footer>
  );
}
