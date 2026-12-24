import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { errText } from "../../lib/errors";
import { formatDate } from "../../lib/format";
import { fmtNumber, useT } from "../../i18n";
import { label, remoteLabels, roleLabels, sourceLabels, typeLabels } from "../../lib/labels";
import { EmptyState } from "../../components/EmptyState";
import { BarList, Sparkline, Stat } from "./charts";

export function MarketTab({ active, onOpenJob, onOpenInbox }: { active: boolean; onOpenJob: (id: number, title: string) => void; onOpenInbox?: () => void }) {
  const t = useT();
  const [rep, setRep] = useState<insights.MarketReport | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!active) return;
    InsightsService.Market()
      .then((r) => {
        setRep(r);
        setError("");
      })
      .catch((e) => setError(errText(e)));
  }, [active]);

  if (error) return <p className="selectable py-4 text-[13px] text-risk">{t("insights.market.loadError", { error })}</p>;
  if (!rep)
    return (
      <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
        <Loader2 size={14} className="animate-spin" />
        {t("common.loading")}
      </div>
    );
  if (rep.open === 0)
    return (
      <div className="flex min-h-[320px]">
        <EmptyState
          title={t("insights.market.empty.title")}
          hint={t("insights.market.empty.hint")}
          action={onOpenInbox ? { label: t("insights.goInbox"), onClick: onOpenInbox } : undefined}
        />
      </div>
    );
  const weekly = rep.weekly ?? [];
  return (
    <div className="space-y-5">
      <div className="grid grid-cols-3 gap-6">
        <Stat label={t("insights.market.stats.open")} value={fmtNumber(rep.open)} />
        <Stat label={t("insights.market.stats.newThisWeek")} value={fmtNumber(rep.newThisWeek)} hint={t("insights.market.stats.newThisWeekHint")} />
        <Stat label={t("insights.market.stats.closingSoon")} value={fmtNumber(rep.closingSoon)} hint={t("insights.market.stats.closingSoonHint")} />
      </div>
      <section className="border-t border-grid pt-4">
        <h3 className="mb-2 text-[15px] font-bold">{t("insights.market.weekly.title")}</h3>
        <Sparkline values={weekly} width={420} height={48} title={t("insights.market.weekly.chartTitle")} />
        <div className="mt-1 flex justify-between text-[12px] text-subtle">
          <span>{rep.weeks?.[0] ? formatDate(rep.weeks[0]) : ""}</span>
          <span>{t("insights.market.weekly.thisWeek", { n: fmtNumber(weekly[weekly.length - 1] ?? 0) })}</span>
        </div>
      </section>
      <div className="grid grid-cols-2 gap-x-8 gap-y-5">
        <BarList title={t("insights.market.by.source")} rows={rep.bySource ?? []} labelOf={(v) => label(sourceLabels, v)} />
        <BarList title={t("insights.market.by.role")} rows={rep.byRole ?? []} labelOf={(v) => (v ? label(roleLabels, v) : t("insights.unclassified"))} />
        <BarList title={t("insights.market.by.type")} rows={rep.byType ?? []} labelOf={(v) => label(typeLabels, v)} />
        <BarList title={t("insights.market.by.remote")} rows={rep.byRemote ?? []} labelOf={(v) => label(remoteLabels, v)} />
        <BarList title={t("insights.market.by.city")} rows={rep.byCity ?? []} labelOf={(v) => v || t("insights.unspecified")} className="col-span-2" />
      </div>
      {(rep.closing ?? []).length > 0 && (
        <section className="border-t border-grid pt-4">
          <h3 className="mb-2 text-[15px] font-bold">{t("insights.market.closing.title")}</h3>
          <ul className="border-t border-grid text-[13px]">
            {(rep.closing ?? []).map((c) => (
              <li key={c.id}>
                <button
                  type="button"
                  onClick={() => onOpenJob(c.id, c.title)}
                  title={t("insights.openInInbox")}
                  className="flex w-full cursor-default items-center gap-3 border-b border-grid px-1 py-1.5 text-left hover:bg-hover"
                >
                  <span className="w-[72px] shrink-0 text-right font-semibold">{c.daysLeft === 0 ? t("insights.market.closing.today") : t("insights.market.closing.days", { count: c.daysLeft })}</span>
                  <span className="flex min-w-0 flex-1 gap-3 truncate">
                    <span className="shrink-0 font-semibold">{c.company}</span>
                    <span className="truncate text-muted">{c.title}</span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
