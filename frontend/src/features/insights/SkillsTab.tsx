import { useEffect, useState } from "react";
import { BookOpen, Check, Loader2, TrendingDown, TrendingUp } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { fmtNumber, fmtPercent, useT } from "../../i18n";
import { EmptyState } from "../../components/EmptyState";
import { Sparkline, Stat } from "./charts";

interface Props {
  active: boolean;
  /** Open the learning plan of a skill (switches tab and generates). */
  onPlan: (skill: string, demand: number) => void;
  onOpenInbox?: () => void;
}

function Trend({ s }: { s: insights.SkillStat }) {
  const t = useT();
  if (!s.trendKnown) return <span className="text-[12px] text-subtle">—</span>;
  const pp = s.trendPp;
  if (Math.abs(pp) < 1) return <span className="text-[12px] text-subtle">{t("insights.skills.trend.flat")}</span>;
  const up = pp > 0;
  return (
    <span className={up ? "inline-flex items-center gap-0.5 text-[12px] text-ok" : "inline-flex items-center gap-0.5 text-[13px] text-risk"} title={t("insights.skills.trend.title")}>
      {up ? <TrendingUp size={11} /> : <TrendingDown size={11} />}
      {t("insights.skills.trend.points", { n: `${up ? "+" : ""}${pp.toFixed(0)}` })}
    </span>
  );
}

export function SkillsTab({ active, onPlan, onOpenInbox }: Props) {
  const t = useT();
  const scopes = [
    { value: "prefs", label: t("insights.skills.scope.prefs") },
    { value: "top", label: t("insights.skills.scope.top") },
    { value: "all", label: t("insights.skills.scope.all") },
  ];
  const [scope, setScope] = useState("prefs");
  const [topN, setTopN] = useState(50);
  const [rep, setRep] = useState<insights.DemandReport | null>(null);
  const [error, setError] = useState("");
  const [showAll, setShowAll] = useState(false);

  useEffect(() => {
    if (!active) return;
    let alive = true;
    InsightsService.Skills(scope, topN)
      .then((r) => {
        if (!alive) return;
        setRep(r);
        setError("");
      })
      .catch((e) => alive && setError(errText(e)));
    return () => {
      alive = false;
    };
  }, [active, scope, topN]);

  const skills = rep?.skills ?? [];
  const max = Math.max(1, ...skills.map((s) => s.count));
  const rows = showAll ? skills : skills.slice(0, 25);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-2">
        <Select aria-label={t("common.whichJobs")} className="w-[230px]" value={scope} onValueChange={setScope} options={scopes} />
        {scope === "top" && (
          <Select
            aria-label={t("common.whichJobs")}
            className="w-[110px]"
            value={String(topN)}
            onValueChange={(v) => setTopN(Number(v))}
            options={[20, 50, 100, 200].map((n) => ({ value: String(n), label: t("insights.skills.topN", { n }) }))}
          />
        )}
        <span className="text-[12px] text-subtle">{t("insights.skills.note")}</span>
      </div>

      {error && <p className="selectable text-[13px] text-risk">{error}</p>}
      {!rep && !error && (
        <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
          <Loader2 size={14} className="animate-spin" />
          {t("common.loading")}
        </div>
      )}

      {rep && (
        <>
          {rep.withSkills === 0 && (
            <div className="flex min-h-[260px]">
              {rep.scope === "top" && rep.jobs === 0 ? (
                <EmptyState
                  title={t("insights.skills.empty.unscoredTitle")}
                  hint={t("insights.skills.empty.unscoredHint")}
                  action={onOpenInbox ? { label: t("insights.goInbox"), onClick: onOpenInbox } : undefined}
                />
              ) : (
                <EmptyState
                  title={rep.jobs === 0 ? t("insights.skills.empty.noJobsTitle") : t("insights.skills.empty.noSkillsTitle")}
                  hint={rep.jobs === 0 ? t("insights.skills.empty.noJobsHint") : t("insights.skills.empty.noSkillsHint", { count: rep.jobs })}
                  action={onOpenInbox ? { label: t("insights.goInbox"), onClick: onOpenInbox } : undefined}
                />
              )}
            </div>
          )}
          <div className="grid grid-cols-3 gap-6">
            <Stat label={t("insights.skills.stats.jobs")} value={fmtNumber(rep.jobs)} />
            <Stat label={t("insights.skills.stats.withSkills")} value={fmtNumber(rep.withSkills)} hint={rep.jobs > rep.withSkills ? t("insights.skills.stats.withSkillsHint") : undefined} />
            <Stat label={t("insights.skills.stats.distinct")} value={fmtNumber(skills.length)} />
          </div>
          {!rep.hasProfile && <p className="border-l-2 border-warning bg-warning/8 px-3 py-2 text-[13px] text-warning">{t(rep.profileUnreadable ? "common.profileUnreadable" : "insights.skills.noProfile")}</p>}

          {rep.hasProfile && (rep.missing ?? []).length > 0 && (
            <section className="border-t border-grid pt-4">
              <h3 className="mb-0.5 text-[15px] font-bold">{t("insights.skills.missing.title")}</h3>
              <p className="mb-2 text-[12px] text-subtle">{t("insights.skills.missing.hint")}</p>
              <ul className="border-t border-grid">
                {(rep.missing ?? []).slice(0, 8).map((s) => (
                  <li key={s.key} className="flex items-center gap-2 border-b border-grid py-1.5 text-[13px]">
                    <span className="min-w-0 flex-1 truncate font-semibold">{s.name}</span>
                    <span className="shrink-0 text-[12px] text-muted">
                      {t("insights.skills.demand", { count: s.count, share: fmtPercent(s.share) })}
                    </span>
                    <Trend s={s} />
                    <Button size="sm" variant="outline" onClick={() => onPlan(s.name, s.count)}>
                      <BookOpen size={12} />
                      {t("insights.skills.missing.plan")}
                    </Button>
                  </li>
                ))}
              </ul>
            </section>
          )}

          <section className="border-t border-grid pt-4">
            <h3 className="mb-2 text-[15px] font-bold">{t("insights.skills.list.title")}</h3>
            {skills.length === 0 && <p className="text-[13px] text-subtle">{t("insights.skills.list.none")}</p>}
            <ul className="space-y-1">
              {rows.map((s) => (
                <li key={s.key} className="grid grid-cols-[minmax(0,11rem)_1fr_auto_auto_auto] items-center gap-3 text-[13px]">
                  <span className="truncate font-semibold" title={s.name}>
                    {s.name}
                  </span>
                  <span className="flex h-2 overflow-hidden rounded-xs bg-hover" title={t("insights.skills.list.barTitle", { required: s.required, nice: s.nice })}>
                    <span className="block h-full bg-lacivert" style={{ width: `${(s.required / max) * 100}%` }} />
                    <span className="block h-full bg-lacivert/35" style={{ width: `${(s.nice / max) * 100}%` }} />
                  </span>
                  <span className="w-[5.5rem] text-right text-[12px] text-muted">
                    {t("insights.skills.demand", { count: s.count, share: fmtPercent(s.share) })}
                  </span>
                  <span className="flex w-[8.5rem] items-center justify-end gap-1.5">
                    <Sparkline values={s.weekly ?? []} width={56} height={16} title={t("insights.skills.list.weeklyTitle")} />
                    <Trend s={s} />
                  </span>
                  {rep.hasProfile ? (
                    s.inProfile ? (
                      <Badge tone="success" title={(s.factIds ?? []).join(", ")}>
                        <Check size={10} className="mr-0.5" />
                        {t("insights.skills.list.have")}
                      </Badge>
                    ) : (
                      <Badge tone="warning">{t("insights.skills.list.missing")}</Badge>
                    )
                  ) : (
                    <span />
                  )}
                </li>
              ))}
            </ul>
            {skills.length > 25 && (
              <Button size="sm" variant="ghost" className="mt-2" onClick={() => setShowAll((v) => !v)}>
                {showAll ? t("insights.skills.list.showFirst") : t("insights.skills.list.showAll", { n: skills.length })}
              </Button>
            )}
            <p className="mt-2 text-[12px] text-subtle">{t("insights.skills.list.legend")}</p>
          </section>
        </>
      )}
    </div>
  );
}
