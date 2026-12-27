import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { Select } from "../../components/ui/select";
import { EmptyState } from "../../components/EmptyState";
import { errText } from "../../lib/errors";
import { label, roleLabels } from "../../lib/labels";
import { formatAmount } from "../../lib/salary";
import { fmtNumber, fmtPercent, useT } from "../../i18n";
import { Stat } from "./charts";

interface Props {
  active: boolean;
  onOpenJob: (id: number, title: string) => void;
  onOpenInbox?: () => void;
}

/** One quiet bar: the middle half of the postings (P25-P75) against the table's largest value, with a tick at the median. */
function RangeBar({ g, top }: { g: insights.SalaryGroup; top: number }) {
  const lo = g.hasIqr ? g.p25 : g.min;
  const hi = g.hasIqr ? g.p75 : g.max;
  const pct = (v: number) => `${Math.min(100, (v / top) * 100)}%`;
  return (
    <span className="relative block h-2 bg-hover" aria-hidden>
      <span className="absolute inset-y-0 bg-lacivert/70" style={{ left: pct(lo), width: `max(2px, calc(${pct(hi)} - ${pct(lo)}))` }} />
      <span className="absolute inset-y-[-2px] w-px bg-ink" style={{ left: pct(g.median) }} />
    </span>
  );
}

function GroupTable({ title, keyHeader, groups, keyLabel, onOpenJob, note }: { title: string; keyHeader: string; groups: insights.SalaryGroup[]; keyLabel: (k: string) => string; onOpenJob: Props["onOpenJob"]; note?: string }) {
  const t = useT();
  const [open, setOpen] = useState<string | null>(null);
  if (groups.length === 0) return null;
  const top = Math.max(1, ...groups.map((g) => g.max));
  return (
    <section className="border-t border-grid pt-4">
      <h3 className="text-[15px] font-bold">{title}</h3>
      {note && <p className="mb-2 text-[12px] text-subtle">{note}</p>}
      <div className="mt-2 grid grid-cols-[minmax(0,12rem)_3.5rem_6.5rem_minmax(0,11rem)_1fr] items-center gap-x-3 border-b border-grid pb-1 text-[12px] text-muted">
        <span>{keyHeader}</span>
        <span className="text-right">{t("insights.salary.table.count")}</span>
        <span className="text-right">{t("insights.salary.table.median")}</span>
        <span>{groups.some((g) => g.hasIqr) ? t("insights.salary.table.middleHalf") : t("insights.salary.table.range")}</span>
        <span />
      </div>
      <ul>
        {groups.map((g) => {
          const id = g.key || "_";
          const isOpen = open === id;
          return (
            <li key={id} className="border-b border-grid text-[13px]">
              <button
                type="button"
                aria-expanded={isOpen}
                onClick={() => setOpen(isOpen ? null : id)}
                className="grid w-full cursor-default grid-cols-[minmax(0,12rem)_3.5rem_6.5rem_minmax(0,11rem)_1fr] items-center gap-x-3 px-0 py-1.5 text-left hover:bg-hover"
              >
                <span className="truncate font-semibold">{keyLabel(g.key)}</span>
                <span className="num text-right">{g.count}</span>
                <span className="text-right font-semibold">{formatAmount(g.median, g.currency)}</span>
                <span className="truncate text-[12px] text-muted">
                  {g.count === 1 ? t("insights.salary.table.single") : `${formatAmount(g.hasIqr ? g.p25 : g.min, g.currency)} – ${formatAmount(g.hasIqr ? g.p75 : g.max, g.currency)}`}
                </span>
                <RangeBar g={g} top={top} />
              </button>
              {isOpen && (
                <ul className="mb-2 ml-3 border-l border-grid">
                  {(g.jobs ?? []).map((j) => (
                    <li key={j.id}>
                      <button
                        type="button"
                        onClick={() => onOpenJob(j.id, j.title)}
                        title={t("insights.openInInbox")}
                        className="flex w-full cursor-default items-baseline gap-3 px-3 py-1 text-left hover:bg-hover"
                      >
                        <span className="w-[88px] shrink-0 text-right text-[12px] font-semibold">{formatAmount(j.monthly, g.currency)}</span>
                        <span className="min-w-0 flex-1 truncate">
                          <span className="font-semibold">{j.company}</span> <span className="text-muted">{j.title}</span>
                        </span>
                        <span className="max-w-[40%] shrink-0 truncate text-[12px] text-subtle" title={t("insights.salary.table.asWritten")}>
                          {j.text}
                        </span>
                      </button>
                    </li>
                  ))}
                  {g.count > (g.jobs ?? []).length && <li className="px-3 py-1 text-[12px] text-subtle">{t("insights.salary.table.showingTop", { count: (g.jobs ?? []).length })}</li>}
                </ul>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

export function SalaryTab({ active, onOpenJob, onOpenInbox }: Props) {
  const t = useT();
  const scopes = [
    { value: "prefs", label: t("insights.salary.scope.prefs") },
    { value: "all", label: t("insights.salary.scope.all") },
  ];
  const [scope, setScope] = useState("prefs");
  const [rep, setRep] = useState<insights.SalaryReport | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!active) return;
    let alive = true;
    InsightsService.Salary(scope, 0)
      .then((r) => {
        if (!alive) return;
        setRep(r);
        setError("");
      })
      .catch((e) => alive && setError(errText(e)));
    return () => {
      alive = false;
    };
  }, [active, scope]);

  const roleName = (k: string) => (k ? label(roleLabels, k) : t("insights.unclassified"));
  const foreign = rep?.foreign ?? [];
  const currencies = Array.from(new Set(foreign.map((g) => g.currency)));

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-2">
        <Select aria-label={t("common.whichJobs")} className="w-[230px]" value={scope} onValueChange={setScope} options={scopes} />
        <span className="text-[12px] text-subtle">{t("insights.salary.note")}</span>
      </div>

      {error && <p className="selectable text-[13px] text-risk">{t("insights.salary.loadError", { error })}</p>}
      {!rep && !error && (
        <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
          <Loader2 size={14} className="animate-spin" />
          {t("common.loading")}
        </div>
      )}

      {rep && rep.jobs === 0 && (
        <div className="flex min-h-[260px]">
          <EmptyState
            title={t("insights.salary.empty.title")}
            hint={t("insights.salary.empty.hint")}
            action={onOpenInbox ? { label: t("insights.goInbox"), onClick: onOpenInbox } : undefined}
          />
        </div>
      )}

      {rep && rep.jobs > 0 && (
        <>
          <div className="grid grid-cols-3 gap-6">
            <Stat label={t("insights.salary.stats.withPay")} value={fmtNumber(rep.withPay)} hint={t("insights.salary.stats.withPayHint", { count: rep.jobs })} />
            <Stat label={t("insights.salary.stats.coverage")} value={fmtPercent(rep.coverage, 1)} hint={t("insights.salary.stats.coverageHint")} />
            <Stat label={t("insights.salary.stats.used")} value={fmtNumber(rep.used)} hint={rep.dropped > 0 ? t("insights.salary.stats.droppedHint", { count: rep.dropped }) : undefined} />
          </div>

          {rep.used === 0 && (
            <p className="text-[13px] text-muted">
              {t("insights.salary.noneReadable")}
            </p>
          )}

          <GroupTable title={t("insights.salary.byRole")} keyHeader={t("insights.salary.table.role")} groups={rep.byRole ?? []} keyLabel={roleName} onOpenJob={onOpenJob} />
          <GroupTable title={t("insights.salary.byCity")} keyHeader={t("insights.salary.table.city")} groups={rep.byCity ?? []} keyLabel={(k) => k} onOpenJob={onOpenJob} note={t("insights.salary.byCityNote")} />

          {currencies.map((cur) => (
            <GroupTable
              key={cur}
              title={t("insights.salary.foreign", { currency: cur })}
              keyHeader={t("insights.salary.table.role")}
              groups={foreign.filter((g) => g.currency === cur)}
              keyLabel={roleName}
              onOpenJob={onOpenJob}
              note={t("insights.salary.foreignNote")}
            />
          ))}

          <section className="border-t border-grid pt-4 text-[12px] leading-relaxed text-subtle">
            <p>
              {t("insights.salary.method")}
            </p>
            <p className="mt-1">
              {t("insights.salary.assumptions")}
              {rep.netConverted > 0 && ` ${t("insights.salary.netConverted", { count: rep.netConverted })}`}{" "}
              {t("insights.salary.minWage", { year: rep.minWageYear, amount: formatAmount(rep.minWageNet, "TRY") })}
            </p>
          </section>
        </>
      )}
    </div>
  );
}
