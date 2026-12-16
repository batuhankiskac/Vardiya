import { useState } from "react";
import { AlertCircle, Ban, Target } from "lucide-react";
import { MatchService, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { formatDateTime } from "../../lib/format";
import { errText } from "../../lib/errors";
import { filterLabels, rubricStatusLabels, rubricWeightLabels, scoreTone } from "../../lib/labels";

const statusTone: Record<string, "success" | "warning" | "danger" | "neutral"> = {
  met: "success",
  partial: "warning",
  not_met: "danger",
  unknown: "neutral",
};

/** Match result of one job: score, hard-filter outcome, rubric rows with the profile facts they cite, gaps. */
export function MatchPanel({ job, onChanged }: { job: model.Job; onChanged: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const r = job.matchReasons;
  const ranked = job.matchStatus === "ranked";
  const failed = r?.filter?.failed ?? [];
  const unknown = r?.filter?.unknown ?? [];

  const run = () => {
    setBusy(true);
    setError("");
    MatchService.Start([job.id], true, true)
      .then(onChanged)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <section className="mt-4 rounded-lg border border-border bg-panel/60 px-3.5 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-[11px] font-semibold tracking-wide text-subtle uppercase">Uygunluk</h3>
        {ranked && (
          <Badge tone={scoreTone(job.matchScore)} className="tabular-nums">
            {Math.round(job.matchScore)} / 100
          </Badge>
        )}
        {job.matchStatus === "filtered_out" && <Badge tone="danger">Sert filtreyle elendi</Badge>}
        {job.matchStatus === "prefiltered" && <Badge tone="outline">Yalnızca ön eleme</Badge>}
        {job.matchStale && <Badge tone="warning">Profil değişti, yeniden eşleştir</Badge>}
        {job.matchedAt && <span className="text-[11px] text-subtle">{formatDateTime(job.matchedAt)}</span>}
        <Button size="sm" variant="outline" className="ml-auto" disabled={busy} onClick={run} title="Bu ilanı LLM ile puanla; sert filtreye takılsa da çalışır">
          <Target size={12} />
          {ranked ? "Yeniden puanla" : "Puanla"}
        </Button>
      </div>
      {error && (
        <div className="mt-2 flex items-start gap-1.5 text-[12px] text-danger">
          <AlertCircle size={13} className="mt-0.5 shrink-0" />
          <span className="selectable">{error}</span>
        </div>
      )}
      {!r && !error && <p className="mt-2 text-[12px] text-subtle">Bu ilan henüz eşleştirilmedi.</p>}
      {r && (
        <div className="mt-2.5 space-y-3">
          {ranked && r.verdict && <p className="selectable text-[13px] leading-relaxed">{r.verdict}</p>}
          {failed.length > 0 && (
            <div>
              <div className="mb-1 flex items-center gap-1 text-[11px] text-danger">
                <Ban size={11} />
                Sert filtre{r.forced ? " (elendi ama sen puanlattın)" : ""}
              </div>
              <ul className="selectable space-y-0.5 text-[12.5px]">
                {failed.map((f) => (
                  <li key={f.filter}>
                    <span className="text-muted">{filterLabels[f.filter] ?? f.filter}:</span> {f.detail}
                  </li>
                ))}
              </ul>
            </div>
          )}
          {ranked && (r.rubric ?? []).length > 0 && (
            <div>
              <div className="mb-1 text-[11px] text-subtle">Gereksinimler</div>
              <ul className="space-y-1.5">
                {(r.rubric ?? []).map((row, i) => (
                  <li key={i} className="rounded-md border border-border/70 bg-elevated px-2.5 py-1.5 text-[12.5px]">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Badge tone={statusTone[row.status] ?? "neutral"}>{rubricStatusLabels[row.status] ?? row.status}</Badge>
                      <span className="selectable font-medium">{row.text}</span>
                      <span className="text-[11px] text-subtle">
                        {rubricWeightLabels[row.weight] ?? row.weight}
                        {row.weightSource === "estimated" ? " (tahmin)" : ""}
                      </span>
                    </div>
                    {row.note && <div className="selectable mt-0.5 text-muted">{row.note}</div>}
                    {(row.factIds ?? []).length > 0 && (
                      <div className="mt-1 flex flex-wrap gap-1">
                        {(row.factIds ?? []).map((id) => (
                          <code key={id} className="rounded bg-hover px-1 text-[10.5px] text-muted" title="Profildeki kanıt">
                            {id}
                          </code>
                        ))}
                      </div>
                    )}
                  </li>
                ))}
              </ul>
              {r.capped && <p className="mt-1 text-[11.5px] text-warning">Karşılanmayan bir şart olduğu için puan en çok 60 ile sınırlandı.</p>}
            </div>
          )}
          {ranked && (r.gaps ?? []).length > 0 && (
            <div>
              <div className="mb-1 text-[11px] text-subtle">Eksikler</div>
              <div className="flex flex-wrap gap-1">
                {(r.gaps ?? []).map((g) => (
                  <Badge key={g} tone="outline">
                    {g}
                  </Badge>
                ))}
              </div>
            </div>
          )}
          {job.matchStatus === "prefiltered" && (
            <p className="text-[12px] text-muted">
              Ön eleme puanı {Math.round(r.prefilter * 100)}/100 ({r.method === "embedding" ? "gömme benzerliği" : "anahtar kelime"}). LLM ile puanlamak için "Puanla".
            </p>
          )}
          {unknown.length > 0 && (
            <details className="text-[12px]">
              <summary className="cursor-default text-muted hover:text-fg">Belirsiz kalan koşullar ({unknown.length}): elemez</summary>
              <ul className="selectable mt-1 space-y-0.5">
                {unknown.map((f) => (
                  <li key={f.filter}>
                    <span className="text-subtle">{filterLabels[f.filter] ?? f.filter}:</span> {f.detail}
                  </li>
                ))}
              </ul>
            </details>
          )}
          {ranked && r.model && (
            <div className="text-[11px] text-subtle">
              {r.provider} · {r.model} · {r.method === "embedding" ? "gömme" : "anahtar kelime"} ön elemesi
            </div>
          )}
        </div>
      )}
    </section>
  );
}
