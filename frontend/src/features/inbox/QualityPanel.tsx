import { useEffect, useState } from "react";
import { AlertTriangle, EyeOff, GitMerge, Undo2 } from "lucide-react";
import { JobService, QualityService, model, type DuplicateInfo } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Badge } from "../../components/ui/badge";
import { errText } from "../../lib/errors";
import { label, sourceLabels } from "../../lib/labels";
import { flagMeta } from "./FlagBadges";
import { openExternal } from "./JobDetail";

interface Props {
  job: model.Job;
  /** A merge/hide changed the pool: refetch the list and the detail. */
  onChanged: () => void;
}

/**
 * "Uyarılar": every quality flag with its explanation, and for duplicates the
 * other copies of the job with merge/hide actions. Renders nothing for a
 * clean job.
 */
export function QualityPanel({ job, onChanged }: Props) {
  const flags = job.flags ?? [];
  const isDup = flags.some((f) => f.code === "duplicate");
  const [info, setInfo] = useState<DuplicateInfo | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let alive = true;
    QualityService.Duplicates(job.id)
      .then((d) => alive && setInfo(d))
      .catch(() => alive && setInfo(null));
    return () => {
      alive = false;
    };
  }, [job.id, isDup, (job.postings ?? []).length]);

  const act = (fn: () => Promise<unknown>) => {
    setBusy(true);
    setError("");
    fn()
      .then(onChanged)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const others = info?.others ?? [];
  const merged = info?.merged ?? [];
  if (flags.length === 0 && merged.length === 0) return null;

  return (
    <section className="mt-4 rounded-lg border border-border bg-panel/60 px-3.5 py-3">
      <h3 className="mb-2 text-[11px] font-semibold tracking-wide text-subtle uppercase">Uyarılar</h3>
      <ul className="space-y-1.5">
        {flags.map((f) => (
          <li key={f.code} className="flex items-start gap-2 text-[12.5px]">
            <Badge tone={flagMeta[f.code]?.tone ?? "neutral"} className="mt-px">
              {flagMeta[f.code]?.label ?? f.code}
            </Badge>
            <span className="selectable text-muted">{f.detail}</span>
          </li>
        ))}
      </ul>

      {others.length > 0 && (
        <div className="mt-3">
          <div className="mb-1 text-[11px] text-subtle">Diğer kaynaklardaki kopyalar</div>
          <ul className="space-y-1">
            {others.map((o) => (
              <li key={o.id} className="flex flex-wrap items-center gap-2 text-[12.5px]">
                <Badge tone="outline">{label(sourceLabels, o.source)}</Badge>
                <button type="button" className="min-w-0 truncate text-accent hover:underline cursor-default" onClick={() => o.url && openExternal(o.url)} title={o.url}>
                  {o.title}
                </button>
                <span className="text-subtle">{o.company}</span>
                <span className="ml-auto flex gap-1">
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => act(() => QualityService.Merge(o.id, job.id))} title="Bu kopyayı bu ilanla birleştir: kopya listeden kalkar, bağlantısı bu ilanda görünür">
                    <GitMerge size={12} />
                    Birleştir
                  </Button>
                  <Button size="sm" variant="ghost" disabled={busy} onClick={() => act(() => JobService.SetUserState(o.id, model.UserState.StateHidden))} title="Bu kopyayı gizle">
                    <EyeOff size={12} />
                    Gizle
                  </Button>
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {merged.length > 0 && (
        <div className="mt-3">
          <div className="mb-1 text-[11px] text-subtle">Bu ilanla birleştirilenler</div>
          <ul className="space-y-1">
            {merged.map((o) => (
              <li key={o.id} className="flex items-center gap-2 text-[12.5px]">
                <Badge tone="outline">{label(sourceLabels, o.source)}</Badge>
                <span className="min-w-0 truncate text-muted">{o.title}</span>
                <Button size="sm" variant="ghost" className="ml-auto" disabled={busy} onClick={() => act(() => QualityService.Unmerge(o.id))}>
                  <Undo2 size={12} />
                  Ayır
                </Button>
              </li>
            ))}
          </ul>
        </div>
      )}
      {error && (
        <div className="mt-2 flex items-start gap-1.5 text-[12px] text-danger">
          <AlertTriangle size={13} className="mt-0.5 shrink-0" />
          <span>{error}</span>
        </div>
      )}
    </section>
  );
}
