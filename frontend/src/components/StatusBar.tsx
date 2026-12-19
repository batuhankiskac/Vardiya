import { useEffect, useState } from "react";
import { AlertCircle, Loader2, Sparkles } from "lucide-react";
import type { model } from "../lib/api";

interface Props {
  fetch: model.FetchProgress;
  pipeline: model.PipelineProgress;
  matching: model.MatchProgress;
}

/** Bottom bar: collection progress and the extraction queue. */
export function StatusBar({ fetch, pipeline, matching }: Props) {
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
            ? `Youthall çekiliyor ${fetch.done}/${fetch.total || "?"}`
            : `İlanlar çekiliyor ${fetch.done}/${fetch.total}`}
        </span>
      )}
      {pipeline.active ? (
        <span className="flex min-w-0 items-center gap-1.5" title={pipeline.current}>
          <Sparkles size={11} className="shrink-0 text-lacivert" />
          <span>
            Ayrıştırılıyor {finished}/{pipeline.total}
          </span>
          {pipeline.failed > 0 && <span className="text-danger">{pipeline.failed} hata</span>}
          {pipeline.current && <span className="max-w-[320px] truncate text-subtle">{pipeline.current}</span>}
        </span>
      ) : (
        showDone && (
          <span className="flex items-center gap-1.5">
            <Sparkles size={11} className="text-subtle" />
            Ayrıştırma bitti: {pipeline.done} tamam
            {pipeline.failed > 0 && <span className="ml-1.5 text-danger">{pipeline.failed} hata</span>}
          </span>
        )
      )}
      {matching.active && (
        <span className="flex min-w-0 items-center gap-1.5" title={matching.current}>
          <Loader2 size={11} className="animate-spin" />
          <span>
            {matching.phase === "rerank" ? `Puanlanıyor ${matching.reranked}/${matching.toRerank}` : "Eşleştiriliyor…"}
          </span>
          {matching.failed > 0 && <span className="text-danger">{matching.failed} hata</span>}
          {matching.current && <span className="max-w-[320px] truncate text-subtle">{matching.current}</span>}
        </span>
      )}
      {!fetch.running && !pipeline.active && !matching.active && !showDone && <span className="text-subtle">Hazır</span>}
      {pipeline.lastError && pipeline.failed > 0 && !pipeline.active && (
        <span className="flex min-w-0 items-center gap-1 text-danger" title={pipeline.lastError}>
          <AlertCircle size={11} className="shrink-0" />
          <span className="truncate">{pipeline.lastError}</span>
        </span>
      )}
    </footer>
  );
}
