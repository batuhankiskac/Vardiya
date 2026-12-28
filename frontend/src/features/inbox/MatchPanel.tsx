import { useState } from "react";
import { AlertCircle, Ban, Target } from "lucide-react";
import { MatchService, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { formatDateTime } from "../../lib/format";
import { errText } from "../../lib/errors";
import { filterLabels, rubricStatusLabels, rubricWeightLabels } from "../../lib/labels";
import { useT } from "../../i18n";

const statusTone: Record<string, "success" | "warning" | "danger" | "neutral"> = {
  met: "success",
  partial: "warning",
  not_met: "danger",
  unknown: "neutral",
};

/** Match result of one job: score, hard-filter outcome, rubric rows with the profile facts they cite, gaps. */
export function MatchPanel({ job, onChanged }: { job: model.Job; onChanged: () => void }) {
  const t = useT();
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
    <section className="mt-6 border-t border-grid pt-4">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-[15px] font-bold">{t("inbox.matchPanel.title")}</h3>
        {job.matchStatus === "filtered_out" && <Badge tone="danger">{t("inbox.matchPanel.hardFiltered")}</Badge>}
        {job.matchStatus === "prefiltered" && <Badge tone="outline">{r && r.local > 0 ? t("inbox.matchPanel.approx") : t("inbox.matchPanel.prefilterOnly")}</Badge>}
        {job.matchStale && <Badge tone="warning">{t(job.matchRewritten ? "inbox.matchPanel.rewritten" : "inbox.matchPanel.stale")}</Badge>}
        {job.matchedAt && <span className="text-[12px] text-subtle">{formatDateTime(job.matchedAt)}</span>}
        <Button size="sm" variant="outline" className="ml-auto" disabled={busy} onClick={run} title={t("inbox.matchPanel.runTitle")}>
          <Target size={12} />
          {ranked ? t("inbox.matchPanel.rescore") : t("inbox.matchPanel.score")}
        </Button>
      </div>
      {error && (
        <div className="mt-2 flex items-start gap-1.5 text-[13px] text-risk">
          <AlertCircle size={13} className="mt-0.5 shrink-0" />
          <span className="selectable">{error}</span>
        </div>
      )}
      {(!r || (job.matchStatus === "" && !(r.local > 0))) && !error && <p className="mt-2 text-[13px] text-muted">{t("inbox.matchPanel.notMatched")}</p>}
      {r && (
        <div className="mt-2.5 space-y-3">
          {ranked && r.verdict && <p className="selectable max-w-[72ch] text-[15px] leading-[1.55]">{r.verdict}</p>}
          {failed.length > 0 && (
            <div>
              <div className="mb-1 flex items-center gap-1 text-[12px] font-semibold text-risk">
                <Ban size={11} />
                {t("inbox.matchPanel.hardFilter")}
                {r.forced ? t("inbox.matchPanel.forced") : ""}
              </div>
              <ul className="selectable space-y-0.5 text-[13px]">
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
              <div className="mb-1 text-[12px] font-semibold text-muted">{t("inbox.matchPanel.requirements")}</div>
              <ul className="border-t border-grid">
                {(r.rubric ?? []).map((row, i) => (
                  <li key={i} className="border-b border-grid py-2 text-[13px]">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Badge tone={statusTone[row.status] ?? "neutral"}>{rubricStatusLabels[row.status] ?? row.status}</Badge>
                      <span className="selectable font-semibold">{row.text}</span>
                      <span className="text-[12px] text-subtle">
                        {rubricWeightLabels[row.weight] ?? row.weight}
                        {row.weightSource === "estimated" ? t("inbox.matchPanel.estimated") : ""}
                      </span>
                    </div>
                    {row.note && <div className="selectable mt-0.5 text-muted">{row.note}</div>}
                    {(row.factIds ?? []).length > 0 && (
                      <div className="mt-1 flex flex-wrap gap-1">
                        {(row.factIds ?? []).map((id) => (
                          <code key={id} className="rounded-xs bg-hover px-1 text-[11px] text-muted" title={t("inbox.matchPanel.evidence")}>
                            {id}
                          </code>
                        ))}
                      </div>
                    )}
                  </li>
                ))}
              </ul>
              {r.capped && <p className="mt-1 text-[12px] text-warning">{t("inbox.matchPanel.capped")}</p>}
            </div>
          )}
          {ranked && (r.gaps ?? []).length > 0 && (
            <div>
              <div className="mb-1 text-[12px] font-semibold text-muted">{t("inbox.matchPanel.gaps")}</div>
              <div className="flex flex-wrap gap-1">
                {(r.gaps ?? []).map((g) => (
                  <Badge key={g} tone="outline">
                    {g}
                  </Badge>
                ))}
              </div>
            </div>
          )}
          {(job.matchStatus === "prefiltered" || job.matchStatus === "") && r.local > 0 && (
            <div className="space-y-1 text-[13px]">
              <p className="max-w-[72ch] text-muted">{t("inbox.matchPanel.approxHint", { score: r.local })}</p>
              {(r.localSkills ?? []).length > 0 && (
                <p>
                  <span className="text-muted">{t("inbox.matchPanel.approxSkills")}</span> {(r.localSkills ?? []).join(", ")}
                </p>
              )}
            </div>
          )}
          {job.matchStatus === "prefiltered" && !(r.local > 0) && (
            <p className="text-[13px] text-muted">
              {t("inbox.matchPanel.prefilterScore", {
                score: Math.round(r.prefilter * 100),
                method: r.method === "embedding" ? t("inbox.matchPanel.methodEmbedding") : t("inbox.matchPanel.methodKeyword"),
              })}
            </p>
          )}
          {unknown.length > 0 && (
            <details className="text-[13px]">
              <summary className="cursor-default rounded-sm text-muted hover:text-ink">{t("inbox.matchPanel.unknownConditions", { n: unknown.length })}</summary>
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
            <dl className="flex flex-wrap gap-x-6 text-[12px]">
              <div className="flex gap-1.5">
                <dt className="text-subtle">{t("inbox.matchPanel.provider")}</dt>
                <dd className="text-muted">{r.provider}</dd>
              </div>
              <div className="flex gap-1.5">
                <dt className="text-subtle">{t("inbox.matchPanel.model")}</dt>
                <dd className="text-muted">{r.model}</dd>
              </div>
              <div className="flex gap-1.5">
                <dt className="text-subtle">{t("inbox.matchPanel.prefilter")}</dt>
                <dd className="text-muted">{r.method === "embedding" ? t("inbox.matchPanel.prefilterEmbedding") : t("inbox.matchPanel.prefilterKeyword")}</dd>
              </div>
            </dl>
          )}
        </div>
      )}
    </section>
  );
}
