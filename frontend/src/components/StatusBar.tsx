import { AlertCircle, Loader2, Sparkles } from "lucide-react";
import type { model } from "../lib/api";

interface Props {
  fetch: model.FetchProgress;
  pipeline: model.PipelineProgress;
}

/** Bottom bar: collection progress and the extraction queue. */
export function StatusBar({ fetch, pipeline }: Props) {
  const finished = pipeline.done + pipeline.failed;
  return (
    <footer className="flex h-6 shrink-0 items-center gap-4 border-t border-border bg-panel px-3 text-[11.5px] text-muted">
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
          <Sparkles size={11} className="shrink-0 text-accent" />
          <span className="tabular-nums">
            Ayrıştırılıyor {finished}/{pipeline.total}
          </span>
          {pipeline.failed > 0 && <span className="text-danger">· {pipeline.failed} hata</span>}
          {pipeline.current && <span className="max-w-[320px] truncate text-subtle">· {pipeline.current}</span>}
        </span>
      ) : (
        pipeline.total > 0 && (
          <span className="flex items-center gap-1.5 tabular-nums">
            <Sparkles size={11} className="text-subtle" />
            Ayrıştırma bitti: {pipeline.done} tamam
            {pipeline.failed > 0 && <span className="text-danger"> · {pipeline.failed} hata</span>}
          </span>
        )
      )}
      {!fetch.running && !pipeline.active && pipeline.total === 0 && <span className="text-subtle">Hazır</span>}
      {pipeline.lastError && pipeline.failed > 0 && !pipeline.active && (
        <span className="flex min-w-0 items-center gap-1 text-danger" title={pipeline.lastError}>
          <AlertCircle size={11} className="shrink-0" />
          <span className="truncate">{pipeline.lastError}</span>
        </span>
      )}
    </footer>
  );
}
