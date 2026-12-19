import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { EmptyState } from "../../components/EmptyState";
import { errText } from "../../lib/errors";
import { label, roleLabels, sourceLabels } from "../../lib/labels";
import { fmtNumber, fmtPercent, useT } from "../../i18n";
import { Stat } from "./charts";

const pct = (v: number) => fmtPercent(v);

interface OutcomeRow {
  key: string;
  label: string;
  applied: number;
  interviewOrOffer: number;
  rejected: number;
  offer: number;
}

function OutcomeTable({ title, labelHeader, rows, hint }: { title: string; labelHeader: string; rows: OutcomeRow[]; hint?: string }) {
  const t = useT();
  return (
    <section>
      <h3 className="mb-0.5 text-[15px] font-bold">{title}</h3>
      {hint && <p className="mb-2 text-[12px] text-subtle">{hint}</p>}
      <table className="w-full text-left text-[12px]">
        <thead>
          <tr className="text-muted">
            <th className="border-b border-grid py-1.5 pr-3 font-semibold">{labelHeader}</th>
            <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.applied")}</th>
            <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.interviewOrOffer")}</th>
            <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.rejected")}</th>
            <th className="border-b border-grid py-1.5 pl-2 text-right font-semibold">{t("insights.funnel.cols.offer")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key} className="border-b border-grid">
              <td className="max-w-[12rem] truncate py-1.5 pr-3" title={r.label}>
                {r.label}
              </td>
              <td className="num px-2 py-1.5 text-right">{r.applied}</td>
              <td className="num px-2 py-1.5 text-right">{r.interviewOrOffer}</td>
              <td className="num px-2 py-1.5 text-right">{r.rejected}</td>
              <td className="num py-1.5 pl-2 text-right">{r.offer}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

function groupRows(groups: insights.FunnelGroup[] | null, labelOf: (v: string) => string): OutcomeRow[] {
  return (groups ?? []).map((g) => ({
    key: g.value,
    label: labelOf(g.value),
    applied: g.applied,
    interviewOrOffer: g.interviewOrOffer,
    rejected: g.rejected,
    offer: g.offer,
  }));
}

const stages: Array<{ key: keyof insights.FunnelTotals; label: "saved" | "preparing" | "applied" | "interview" | "offer" | "rejected" }> = [
  { key: "saved", label: "saved" },
  { key: "preparing", label: "preparing" },
  { key: "applied", label: "applied" },
  { key: "interview", label: "interview" },
  { key: "offer", label: "offer" },
  { key: "rejected", label: "rejected" },
];

export function FunnelView({ active, onOpenInbox }: { active: boolean; onOpenInbox?: () => void }) {
  const t = useT();
  const [rep, setRep] = useState<insights.FunnelReport | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!active) return;
    let alive = true;
    InsightsService.Funnel()
      .then((r) => {
        if (!alive) return;
        setRep(r);
        setError("");
      })
      .catch((e) => alive && setError(errText(e)));
    return () => {
      alive = false;
    };
  }, [active]);

  if (error) return <p className="selectable py-4 text-[13px] text-risk">{t("insights.funnel.loadError", { error })}</p>;
  if (!rep)
    return (
      <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
        <Loader2 size={14} className="animate-spin" />
        {t("common.loading")}
      </div>
    );

  const tot = rep.totals;
  const stageMax = Math.max(1, ...stages.map((s) => Number(tot[s.key] ?? 0)));
  const advice = rep.thresholdAdvice;
  const candidates = advice?.candidates ?? [];
  const buckets = rep.scoreBuckets ?? [];

  return (
    <div className="space-y-5">
      <p className="text-[12px] text-subtle">
        {t("insights.funnel.note")}
      </p>

      <div className="grid grid-cols-4 gap-6">
        <Stat label={t("insights.funnel.stats.discovered")} value={fmtNumber(tot.discovered)} />
        <Stat label={t("insights.funnel.stats.applied")} value={fmtNumber(tot.applied)} />
        <Stat label={t("insights.funnel.stats.responses")} value={fmtNumber(tot.responses)} hint={t("insights.funnel.stats.ofApplied", { pct: pct(tot.responseRate) })} />
        <Stat label={t("insights.funnel.cols.offer")} value={fmtNumber(tot.offer)} hint={t("insights.funnel.stats.ofApplied", { pct: pct(tot.offerRate) })} />
      </div>

      <section className="border-t border-grid pt-4">
        <h3 className="mb-2 text-[15px] font-bold">{t("insights.funnel.stages.title")}</h3>
        <div className="grid grid-cols-6 gap-4">
          {stages.map((s) => {
            const count = Number(tot[s.key] ?? 0);
            return (
              <div key={s.key} className="border-t border-grid pt-2">
                <div className="num text-[18px] leading-tight font-bold">{fmtNumber(count)}</div>
                <div className="text-[12px] text-muted">{t(`insights.funnel.stages.${s.label}`)}</div>
                <div className="mt-1 h-1.5 overflow-hidden bg-hover">
                  <span className="block h-full bg-lacivert" style={{ width: `${Math.max(2, (count / stageMax) * 100)}%` }} />
                </div>
              </div>
            );
          })}
        </div>
        <div className="mt-3 flex flex-wrap gap-x-6 gap-y-1 text-[12px] text-muted">
          <span>
            {t("insights.funnel.rates.response")} <span className="num text-ink">{pct(tot.responseRate)}</span>
          </span>
          <span>
            {t("insights.funnel.rates.interview")} <span className="num text-ink">{pct(tot.interviewRate)}</span>
          </span>
          <span>
            {t("insights.funnel.rates.offer")} <span className="num text-ink">{pct(tot.offerRate)}</span>
          </span>
        </div>
      </section>

      {!rep.hasData ? (
        <div className="flex min-h-[320px]">
          <EmptyState
            title={t("insights.funnel.empty.title")}
            hint={t("insights.funnel.empty.hint")}
            action={onOpenInbox ? { label: t("insights.goInbox"), onClick: onOpenInbox } : undefined}
          />
        </div>
      ) : (
        <>
          <section className="border-t border-grid pt-4">
            <div className="flex flex-wrap items-baseline gap-2">
              <h3 className="text-[15px] font-bold">{t("insights.funnel.advice.title")}</h3>
              {advice?.recommended !== null && advice?.recommended !== undefined && (
                <Badge tone="accent">{t("insights.funnel.advice.recommended", { n: advice.recommended })}</Badge>
              )}
            </div>
            <p className="mt-1 selectable text-[13px] text-muted">{advice?.reason}</p>
            <p className="mt-1 text-[12px] text-subtle">
              {t("insights.funnel.advice.hint", { n: advice?.minSample ?? 10 })}
            </p>
            {candidates.length > 0 && (
              <details className="mt-2 text-[13px]">
                <summary className="cursor-default rounded-sm text-muted hover:text-ink">{t("insights.funnel.advice.candidates", { n: candidates.length })}</summary>
                <table className="mt-2 w-full text-left text-[12px]">
                  <thead>
                    <tr className="text-muted">
                      <th className="border-b border-grid py-1.5 pr-3 font-semibold">{t("insights.funnel.advice.threshold")}</th>
                      <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.advice.sample")}</th>
                      <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.interviewOrOffer")}</th>
                      <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.rejected")}</th>
                      <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.offer")}</th>
                      <th className="border-b border-grid py-1.5 pl-2 text-right font-semibold">{t("insights.funnel.advice.positiveRate")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {candidates.map((c) => (
                      <tr key={c.threshold} className="border-b border-grid">
                        <td className="num py-1.5 pr-3">{c.threshold}+</td>
                        <td className="num px-2 py-1.5 text-right">{c.sample}</td>
                        <td className="num px-2 py-1.5 text-right">{c.interviewOrOffer}</td>
                        <td className="num px-2 py-1.5 text-right">{c.rejected}</td>
                        <td className="num px-2 py-1.5 text-right">{c.offer}</td>
                        <td className="num py-1.5 pl-2 text-right">{c.sample > 0 ? pct(c.positiveRate) : "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </details>
            )}
          </section>

          <section className="border-t border-grid pt-4">
            <h3 className="mb-0.5 text-[15px] font-bold">{t("insights.funnel.score.title")}</h3>
            <p className="mb-2 text-[12px] text-subtle">
              {t("insights.funnel.score.hint", { count: rep.appliedWithScore })}
            </p>
            {rep.appliedWithScore === 0 ? (
              <p className="text-[13px] text-muted">
                {t("insights.funnel.score.none")}
                {onOpenInbox && (
                  <Button size="sm" variant="outline" className="ml-2" onClick={onOpenInbox}>
                    {t("insights.goInbox")}
                  </Button>
                )}
              </p>
            ) : (
              <table className="w-full text-left text-[12px]">
                <thead>
                  <tr className="text-muted">
                    <th className="border-b border-grid py-1.5 pr-3 font-semibold">{t("insights.funnel.score.range")}</th>
                    <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.applied")}</th>
                    <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.interviewOrOffer")}</th>
                    <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">{t("insights.funnel.cols.rejected")}</th>
                    <th className="border-b border-grid py-1.5 pl-2 text-right font-semibold">{t("insights.funnel.cols.offer")}</th>
                  </tr>
                </thead>
                <tbody>
                  {buckets.map((b) => (
                    <tr key={b.label} className="border-b border-grid">
                      <td className="num py-1.5 pr-3">{b.label}</td>
                      <td className="num px-2 py-1.5 text-right">{b.applied}</td>
                      <td className="num px-2 py-1.5 text-right">{b.interviewOrOffer}</td>
                      <td className="num px-2 py-1.5 text-right">{b.rejected}</td>
                      <td className="num py-1.5 pl-2 text-right">{b.offer}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </section>

          <div className="grid grid-cols-2 gap-x-8 gap-y-5 border-t border-grid pt-4">
            <OutcomeTable
              title={t("insights.market.by.source")}
              labelHeader={t("insights.funnel.cols.source")}
              rows={groupRows(rep.bySource, (v) => label(sourceLabels, v) || t("insights.unspecified"))}
            />
            <OutcomeTable
              title={t("insights.market.by.role")}
              labelHeader={t("insights.funnel.cols.role")}
              rows={groupRows(rep.byRole, (v) => (v ? label(roleLabels, v) : t("insights.unclassified")))}
            />
          </div>
          {((rep.bySource ?? []).length === 0 || (rep.byRole ?? []).length === 0) && (
            <p className="text-[12px] text-subtle">{t("insights.funnel.noGroupData")}</p>
          )}
        </>
      )}
    </div>
  );
}
