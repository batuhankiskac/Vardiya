import { useCallback, useEffect, useState } from "react";
import { RefreshCw, AlertCircle, Plus } from "lucide-react";
import { confirmAction } from "../../lib/confirm";
import { SourceService, model, type YouthallInfo } from "../../lib/api";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Separator } from "../../components/ui/separator";
import { Select } from "../../components/ui/select";
import { formatDateTime, relativeTime } from "../../lib/format";
import { fmtNumber, tDynamic, useT } from "../../i18n";
import { AddCompanyDialog } from "./AddCompanyDialog";
import { SourceConfigDialog } from "./SourceConfigDialog";
import { SourceRow } from "./SourceRow";
import { Watchlist } from "./Watchlist";
import { CustomSources } from "./CustomSources";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { cn } from "../../lib/cn";

interface Props {
  progress: model.FetchProgress;
  /** On screen: the inbox and settings may have changed what is shown here. */
  active: boolean;
}

export function SourcesPage({ progress, active }: Props) {
  const t = useT();
  const [rows, setRows] = useState<model.SourceStatus[]>([]);
  const [error, setError] = useState("");
  // Apart from error: a reload after every source must not wipe what an action said.
  const [loadError, setLoadError] = useState("");
  const [yt, setYt] = useState<YouthallInfo | null>(null);
  const [hours, setHours] = useState(0);
  const [adding, setAdding] = useState(false);
  const [configFor, setConfigFor] = useState<model.SourceStatus | null>(null);

  const listReq = useLatestRequest();
  const load = useCallback(() => {
    const isLatest = listReq.begin();
    SourceService.ListSources()
      .then((r) => {
        if (!isLatest()) return; // an older list would undo a switch
        setRows(r ?? []);
        setLoadError("");
      })
      .catch((e) => isLatest() && setLoadError(errText(e)));
  }, [listReq]);

  // Reload on mount and after every company finishes (progress.done moves).
  useEffect(load, [load, progress.done, progress.running, active]);

  useEffect(() => {
    SourceService.YouthallStatus()
      .then(setYt)
      .catch(() => {});
  }, [progress.done, progress.running]);

  useEffect(() => {
    SourceService.AutoRefreshHours()
      .then(setHours)
      .catch(() => {});
  }, []);

  const changeHours = (v: string) => {
    const before = hours;
    const n = Number(v);
    setHours(n);
    SourceService.SetAutoRefreshHours(n).catch((e) => {
      setHours(before);
      setError(errText(e));
    });
  };

  const toggle = (slug: string, enabled: boolean) => {
    setError("");
    SourceService.SetSourceEnabled(slug, enabled)
      .then(load)
      .catch((e) => setError(errText(e)));
  };

  const remove = async (r: model.SourceStatus) => {
    if (!(await confirmAction(t("sources.page.confirmRemove", { name: r.company.name }), t("common.delete")))) return;
    setError("");
    SourceService.RemoveCompany(r.company.slug)
      .then(load)
      .catch((e) => setError(errText(e)));
  };

  const start = (fn: () => Promise<void>) => {
    setError("");
    fn().catch((e) => setError(errText(e)));
  };

  const running = progress.running;
  const pct = progress.total ? Math.round((progress.done / progress.total) * 100) : 0;
  // A board the user added as a whole has the jobs of the listed source for some countries too.
  const partOfOwn = (r: model.SourceStatus) =>
    !r.company.userAdded &&
    (r.company.countries ?? []).length > 0 &&
    rows.some((o) => o.company.userAdded && o.company.ats === r.company.ats && o.company.region === r.company.region && o.company.board.toLowerCase() === r.company.board.toLowerCase());
  const totalJobs = rows.reduce((n, r) => n + (partOfOwn(r) ? 0 : r.jobCount), 0);
  const failing = rows.filter((r) => r.lastError && !r.company.disabled).length;
  const groups: { kind: string; title: string; hint: string; rows: model.SourceStatus[] }[] = [
    { kind: "platform", title: t("sources.groups.platform.title"), hint: t("sources.groups.platform.hint"), rows: [] },
    { kind: "aggregator", title: t("sources.groups.aggregator.title"), hint: t("sources.groups.aggregator.hint"), rows: [] },
    { kind: "ats", title: t("sources.groups.ats.title"), hint: t("sources.groups.ats.hint"), rows: [] },
  ];
  // Optional `pack` (e.g. "tech"): sources of a themed pack get their own section instead of their kind's.
  // Company.pack is filled by SourceService.ListSources from companies.yaml.
  const packOf = (r: model.SourceStatus) => r.company.pack || "";
  const packGroups: typeof groups = [];
  for (const r of rows) {
    const pk = packOf(r);
    if (pk) {
      let g = packGroups.find((x) => x.kind === `pack:${pk}`);
      if (!g) packGroups.push((g = { kind: `pack:${pk}`, title: tDynamic(`sources.packs.${pk}.title`, undefined, pk), hint: tDynamic(`sources.packs.${pk}.hint`, undefined, t("sources.packs.default")), rows: [] }));
      g.rows.push(r);
    } else (groups.find((g) => g.kind === r.kind) ?? groups[2]).rows.push(r);
  }
  groups.push(...packGroups);

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 px-6", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">{t("sources.title")}</h1>
        <span className="flex gap-3 text-[13px] text-muted">
          <span>{t("sources.page.sources", { count: rows.length })}</span>
          <span>{t("sources.page.openJobs", { count: totalJobs })}</span>
          {failing > 0 && <span className="font-semibold text-risk">{t("sources.page.failing", { count: failing })}</span>}
        </span>
        <div className="ml-auto flex flex-wrap items-center gap-2" style={noDragStyle}>
          <label className="flex items-center gap-1.5 text-[13px] text-muted" title={t("sources.page.autoTitle")}>
            {t("sources.page.auto")}
            <Select
              className="w-[110px]"
              value={String(hours)}
              onValueChange={changeHours}
              options={[
                { value: "0", label: t("sources.page.autoOff") },
                { value: "1", label: t("sources.page.everyHours", { count: 1 }) },
                { value: "3", label: t("sources.page.everyHours", { count: 3 }) },
                { value: "6", label: t("sources.page.everyHours", { count: 6 }) },
                { value: "12", label: t("sources.page.everyHours", { count: 12 }) },
                { value: "24", label: t("sources.page.daily") },
              ]}
            />
          </label>
          <Button size="sm" variant="outline" onClick={() => setAdding(true)}>
            <Plus size={12} />
            {t("sources.add.title")}
          </Button>
          <Button size="sm" variant="primary" disabled={running} onClick={() => start(SourceService.FetchAll)}>
            <RefreshCw size={12} className={cn(running && "animate-spin")} />
            {t("sources.page.fetchAll")}
          </Button>
        </div>
      </div>

      {(running || progress.finishedAt) && (
        <div className="shrink-0 px-6 pb-3">
          <div className="h-1 overflow-hidden bg-hover">
            <div className="h-full bg-lacivert transition-[width] duration-300" style={{ width: `${running ? pct : 100}%` }} />
          </div>
          <div className="mt-1.5 flex flex-wrap gap-x-3 text-[12px] text-muted">
            {running ? (
              <span>
                {t("sources.page.fetching", { done: progress.done, total: progress.total })}
              </span>
            ) : (
              <span>{t("sources.page.finished", { ago: relativeTime(progress.finishedAt) })}</span>
            )}
            <span>{t("sources.page.jobsSeen", { count: progress.jobsSeen })}</span>
            <span>{t("sources.page.newJobs", { count: progress.newJobs })}</span>
            {progress.failed > 0 && <span className="text-danger">{t("sources.page.errors", { count: progress.failed })}</span>}
          </div>
        </div>
      )}
      {(error || loadError) && <div className="px-6 pb-2 text-[13px] text-risk selectable">{error || loadError}</div>}
      {yt && (
        <div className="flex shrink-0 flex-wrap items-center gap-x-6 gap-y-2 border-t border-grid bg-paper px-6 py-3 text-[13px]">
          <div>
            <div className="font-semibold">Youthall</div>
            <div className="text-[12px] text-muted">{t("sources.youthall.hint")}</div>
          </div>
          <span className="text-muted">
            {t("sources.youthall.counts", { open: fmtNumber(yt.open), jobs: fmtNumber(yt.jobs) })}
          </span>
          <span className="text-muted" title={formatDateTime(yt.lastRunAt)}>
            {yt.lastRunAt ? t("sources.youthall.lastRun", { ago: relativeTime(yt.lastRunAt), fetched: yt.lastFetched, added: yt.lastNew }) : t("sources.youthall.neverRun")}
          </span>
          {yt.lastError && (
            <span className="flex max-w-[320px] items-center gap-1 text-risk" title={yt.lastError}>
              <AlertCircle size={13} className="shrink-0" />
              <span className="truncate">{yt.lastError}</span>
            </span>
          )}
          <div className="ml-auto">
            <Button
              size="sm"
              variant="outline"
              disabled={running}
              onClick={() => start(SourceService.FetchYouthall)}
              title={t("sources.youthall.fetchTitle")}
            >
              <RefreshCw size={12} className={cn(running && progress.current === "youthall" && "animate-spin")} />
              {t("sources.youthall.fetch")}
            </Button>
          </div>
        </div>
      )}
      <Separator />

      <ScrollArea className="flex-1">
        <Watchlist refreshKey={`${progress.done}:${progress.running}:${active}`} />
        {groups
          .filter((g) => g.rows.length > 0)
          .map((g) => (
            <section key={g.kind} className="pb-3">
              <div className="sticky top-0 z-10 flex items-baseline gap-3 border-b border-grid bg-sheet px-6 pt-4 pb-2">
                <h2 className="text-[18px] font-bold">{g.title}</h2>
                <span className="flex gap-3 text-[12px] text-muted">
                  <span>{t("sources.page.sources", { count: g.rows.length })}</span>
                  <span>{t("sources.page.openJobs", { count: g.rows.reduce((n, r) => n + r.jobCount, 0) })}</span>
                  <span className="text-subtle">{g.hint}</span>
                </span>
              </div>
              <table className="w-full border-collapse text-[13px]">
                <thead>
                  <tr className="text-left text-[12px] font-semibold text-muted">
                    <th className="w-8 pl-6" />
                    <th className="px-2 py-1.5 font-semibold">{t("sources.cols.source")}</th>
                    <th className="px-2 py-1.5 font-semibold">{t("sources.cols.type")}</th>
                    <th className="px-2 py-1.5 text-right font-semibold">{t("sources.cols.open")}</th>
                    <th className="px-2 py-1.5 text-right font-semibold">{t("sources.cols.closed")}</th>
                    <th className="px-2 py-1.5 font-semibold">{t("sources.cols.lastFetch")}</th>
                    <th className="px-2 py-1.5 font-semibold">{t("sources.cols.status")}</th>
                    <th className="px-6 py-1.5" />
                  </tr>
                </thead>
                <tbody>
                  {g.rows.map((r) => (
                    <SourceRow
                      key={r.company.slug}
                      row={r}
                      running={running}
                      fetching={running && progress.current === r.company.slug}
                      onToggle={(on) => toggle(r.company.slug, on)}
                      onFetch={() => start(() => SourceService.FetchCompany(r.company.slug))}
                      onConfig={() => setConfigFor(r)}
                      onRemove={() => remove(r)}
                    />
                  ))}
                </tbody>
              </table>
            </section>
          ))}
        <CustomSources />
      </ScrollArea>
      <AddCompanyDialog
        open={adding}
        onClose={() => setAdding(false)}
        onAdded={(slug) => {
          load();
          start(() => SourceService.FetchCompany(slug));
        }}
      />
      <SourceConfigDialog source={configFor} onClose={() => setConfigFor(null)} onSaved={load} />
    </div>
  );
}
