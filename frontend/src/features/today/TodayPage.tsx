import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { CalendarClock, EyeOff, FileText, Hourglass, Loader2, Target, X, Bookmark, RefreshCw, FileDown } from "lucide-react";
import { AutopilotFinished, AutopilotService, JobService, MatchService, TodayService, autopilot, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { cn } from "../../lib/cn";
import { once } from "../../lib/dom";
import { emitCommand } from "../../lib/commands";
import { errText } from "../../lib/errors";
import { inJobOrder } from "../../lib/jobQueue";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { formatDeadlineDate, relativeTime } from "../../lib/format";
import { label, sourceLabels, stateLabels } from "../../lib/labels";
import { programState } from "../../lib/vocab.generated";
import { MatchEdge } from "../../components/MatchMeter";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { toast } from "../../lib/toast";
import { fmtDate, fmtNumber, useT } from "../../i18n";
import { whenLabel } from "../tracker/time";
import { ProgramsService, type ProgramView } from "../programs/api";
import { daysUntil } from "../programs/dates";

const WINDOW_DAYS = 30;

interface ProgramItem {
  v: ProgramView;
  kind: "closing" | "open" | "opening" | "opens-soon";
  days: number;
}

/** Real data from the programs service: tracked programs opening or closing within 30 days, and eligible untracked ones opening soon. */
function upcomingPrograms(list: ProgramView[]): ProgramItem[] {
  const out: ProgramItem[] = [];
  for (const v of list) {
    const open = v.window.open ? daysUntil(v.window.open) : null;
    const close = v.window.close ? daysUntil(v.window.close) : null;
    const tracked = v.tracking.tracked;
    if (!tracked && v.eligibility.verdict === "no") continue;
    if (v.state === programState.Open && close !== null && close >= 0 && close <= WINDOW_DAYS && tracked) {
      out.push({ v, kind: "closing", days: close });
    } else if (v.state === programState.Upcoming && open !== null && open >= 0 && (v.openNow || open <= WINDOW_DAYS)) {
      out.push({ v, kind: v.openNow ? "open" : tracked ? "opening" : "opens-soon", days: v.openNow ? 0 : open });
    }
  }
  return out.sort((a, b) => a.days - b.days);
}

function programWhen(t: ReturnType<typeof useT>, d: number, closing: boolean): string {
  if (closing) return d === 0 ? t("today.programs.closesToday") : d === 1 ? t("today.programs.closesTomorrow") : t("today.programs.closesIn", { count: d });
  return d === 0 ? t("today.programs.opensToday") : d === 1 ? t("today.programs.opensTomorrow") : t("today.programs.opensIn", { count: d });
}

interface Props {
  /** Programs section is shown only for students / new graduates. */
  studentMode: boolean;
  active: boolean;
  /** Changes whenever a fetch/extraction run ended, so the page reloads. */
  refreshKey: string;
  matching: model.MatchProgress;
  onOpenJob: (id: number, title: string, userState: string) => void;
  onPrepare: (id: number) => void;
  onOpenSettings: () => void;
  onOpenTracker: () => void;
}

/** A roster section: a plain heading over grid-ruled rows. */
function Section({ title, right, children }: { title: string; right?: React.ReactNode; children: React.ReactNode }) {
  return (
    <section className="pt-7">
      <div className="flex items-baseline gap-3 border-b border-grid pb-2">
        <h2 className="text-[18px] font-bold">{title}</h2>
        <div className="ml-auto flex items-center gap-2">{right}</div>
      </div>
      {children}
    </section>
  );
}

/** Row grid: time/date column | what | action. */
const rowClass = "grid grid-cols-[120px_minmax(0,1fr)_auto] items-center gap-x-4 border-b border-grid py-2";

function Empty({ children }: { children: React.ReactNode }) {
  return <p className="py-3 text-[13px] text-muted">{children}</p>;
}

function UsageBar({ label, u }: { label: string; u: autopilot.Usage }) {
  const pct = u.cap > 0 ? Math.min(100, Math.round((u.used / u.cap) * 100)) : 100;
  return (
    <div className={rowClass}>
      <span className="text-right text-[13px] font-semibold">
        {u.used} / {u.cap}
      </span>
      <div className="flex min-w-0 items-center gap-3">
        <span className="w-[140px] shrink-0 text-[13px]">{label}</span>
        <div className="h-1.5 max-w-[240px] flex-1 bg-grid">
          <div className={cn("h-full", pct >= 100 ? "bg-warning" : "bg-lacivert")} style={{ width: `${pct}%` }} />
        </div>
      </div>
      <span />
    </div>
  );
}

function AutopilotSection({ st, onRun, onOpenSettings, running }: { st: autopilot.Status; onRun: () => void; onOpenSettings: () => void; running: boolean }) {
  const t = useT();
  const last = st.lastRun;
  const f = st.funnel;
  const funnel: Array<[number, string]> = [
    [f.candidate, t("today.autopilot.candidate")],
    [f.extracting, t("today.autopilot.extracting")],
    [f.ready, t("today.autopilot.ready")],
    [f.rankedToday, t("today.autopilot.rankedToday")],
    [f.skippedToday, t("today.autopilot.skippedToday")],
  ];
  return (
    <Section
      title={t("today.autopilot.title")}
      right={
        st.enabled ? (
          <Button size="sm" variant="outline" disabled={running || st.running} onClick={onRun}>
            {running || st.running ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
            {t("today.autopilot.runNow")}
          </Button>
        ) : (
          <Badge tone="outline">{t("today.autopilot.off")}</Badge>
        )
      }
    >
      {!st.enabled ? (
        <div className="max-w-[72ch] py-3 text-[13px] text-muted">
          {t("today.autopilot.offHint")}{" "}
          <button type="button" className="cursor-default font-semibold text-lacivert hover:underline" onClick={onOpenSettings}>
            {t("today.openInSettings")}
          </button>
        </div>
      ) : (
        <>
          <UsageBar label={t("today.autopilot.extractToday")} u={st.extract} />
          <UsageBar label={t("today.autopilot.rerankToday")} u={st.rerank} />
          {st.waiting && <div className="border-b border-grid py-2 pl-[136px] text-[13px] text-warning">{st.waiting}</div>}
          <dl className="grid grid-cols-5 border-b border-grid py-2">
            {funnel.map(([n, label]) => (
              <div key={label} className="flex flex-col">
                <dt className="order-2 text-[12px] text-muted">{label}</dt>
                <dd className="text-[15px] font-semibold">{n}</dd>
              </div>
            ))}
          </dl>
          <div className="py-2 text-[13px] text-muted">
            {last ? (
              <>
                {t("today.autopilot.lastRun", { ago: relativeTime(last.finishedAt || last.startedAt), summary: last.summary || t("today.autopilot.nothingToDo") })}
                {last.error && <span className="ml-1 text-risk">({last.error})</span>}
              </>
            ) : (
              t("today.autopilot.neverRan")
            )}
          </div>
        </>
      )}
    </Section>
  );
}

/**
 * Next step when the pool holds jobs that were never scored. The numbers come
 * from TodayService (Unscored = open, untriaged, never matched; Eligible = those
 * passing the hard filters). The button runs the same engine run as the inbox
 * "Eşleştir" (MatchService.StartUnscored), so topN and provider quota apply; the
 * confirm step states that cost, like the inbox one does.
 */
function UnscoredRow({
  data,
  progress,
  topN,
  busy,
  onStart,
  onOpenSettings,
}: {
  data: autopilot.Today;
  progress: model.MatchProgress | null;
  topN: number;
  busy: boolean;
  onStart: () => void;
  onOpenSettings: () => void;
}) {
  const t = useT();
  const [confirm, setConfirm] = useState(false);
  const scoring = !!progress?.active;
  return (
    <div className="border-b border-grid py-3">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <p className="min-w-0 max-w-[72ch] flex-1 text-[13px]">
          <span className="font-semibold">{t("today.unscored.count", { count: data.unscored })}</span>{" "}
          {!data.hasProfile
            ? t(data.profileUnreadable ? "common.profileUnreadable" : "today.unscored.needProfile")
            : data.unscoredEligible > 0
              ? t("today.unscored.eligible", { count: data.unscoredEligible })
              : t("today.unscored.noneEligible")}
        </p>
        {scoring ? (
          <span className="flex items-center gap-2 text-[13px] text-muted" role="status">
            <Loader2 size={13} className="animate-spin" />
            {progress?.phase === "rerank" ? t("today.unscored.scoring", { done: progress.reranked, total: progress.toRerank }) : progress?.phase === "prefilter" ? t("today.unscored.prefilter") : t("today.unscored.filtering")}
            <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => MatchService.Cancel()} title={t("today.unscored.stop")} aria-label={t("today.unscored.stopAria")}>
              <X size={12} />
            </Button>
          </span>
        ) : (
          data.hasProfile &&
          data.unscoredEligible > 0 &&
          !confirm && (
            <Button size="sm" variant="primary" disabled={busy} onClick={() => setConfirm(true)}>
              <Target size={12} />
              {t("today.unscored.scoreBest")}
            </Button>
          )
        )}
      </div>
      {confirm && !scoring && (
        <div className="mt-2 flex flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1.5 text-[13px]">
          <span>
            {t("today.unscored.confirm", { count: data.unscoredEligible, topN })}
          </span>
          <Button
            size="sm"
            variant="primary"
            disabled={busy}
            onClick={() => {
              setConfirm(false);
              onStart();
            }}
          >
            {t("today.unscored.confirmButton")}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setConfirm(false)}>
            {t("common.cancel")}
          </Button>
        </div>
      )}
      {!data.autopilot.enabled && (
        <p className="mt-1.5 text-[12px] text-muted">
          {t("today.unscored.autopilotOff")}{" "}
          <button type="button" className="cursor-default rounded-sm font-semibold text-lacivert hover:underline" onClick={onOpenSettings}>
            {t("today.openInSettings")}
          </button>
        </p>
      )}
    </div>
  );
}

/** What takes the place of UnscoredRow without a provider: why the numbers are approximate, and the way to better ones. */
function NoProviderRow({ data, onOpenSettings }: { data: autopilot.Today; onOpenSettings: () => void }) {
  const t = useT();
  return (
    <div className="border-b border-grid py-3 text-[13px]">
      <p className="max-w-[72ch]">
      {!data.hasProfile ? (
        <>
          <span className="font-semibold">{t("today.unscored.count", { count: data.unscored })}</span>{" "}
          {t(data.profileUnreadable ? "common.profileUnreadable" : "today.unscored.needProfile")}
        </>
      ) : data.unscoredEligible === 0 ? (
        t("today.unscored.noneEligible")
      ) : (
        <>
          {t("today.approx.hint")}{" "}
          <button type="button" className="cursor-default rounded-sm font-semibold text-lacivert hover:underline" onClick={onOpenSettings}>
            {t("today.approx.connect")}
          </button>
        </>
      )}
      </p>
    </div>
  );
}

/** One suggested job; `approx` marks a local estimate, not a provider's score. */
interface RowItem {
  id: number;
  title: string;
  company: string;
  city: string;
  source: string;
  score: number;
  fresh: boolean;
  deadline: string;
  state: string;
  /** Why it fits: the provider's verdict or the matching skills. */
  why: string;
  approx: boolean;
}

function MatchRow({ m, onOpen, onSave, onHide, onPrepare }: { m: RowItem; onOpen: () => void; onSave: () => void; onHide: () => void; onPrepare: () => void }) {
  const t = useT();
  return (
    <div className={cn(rowClass, "relative items-start")}>
      <MatchEdge score={m.score} scored approx={m.approx} />
      <div className="flex items-center justify-end gap-2 pt-0.5">
        {m.fresh && <span className="text-[12px] font-semibold text-lacivert">{t("today.match.fresh")}</span>}
        <span className={cn("num text-[15px] font-bold", m.approx && "text-muted")} title={m.approx ? t("today.approx.scoreTitle") : t("today.match.scoreTitle")}>
          {m.approx && "~"}
          {m.score}
        </span>
      </div>
      <button type="button" onClick={onOpen} className="min-w-0 cursor-default rounded-sm text-left">
        <div className="truncate text-[13px] font-semibold">{m.title}</div>
        <div className="flex min-w-0 flex-wrap gap-x-3 text-[12px] text-muted">
          <span className="text-ink">{m.company}</span>
          {m.city && <span>{m.city}</span>}
          <span>{label(sourceLabels, m.source)}</span>
          {m.deadline && <span>{t("today.match.deadline", { date: formatDeadlineDate(m.deadline) })}</span>}
        </div>
        {m.why && <div className="mt-0.5 max-w-[72ch] text-[12px] text-subtle">{m.why}</div>}
      </button>
      <div className="flex shrink-0 items-center gap-1">
        <Button size="sm" variant="primary" onClick={onPrepare} title={t("today.match.prepareTitle")}>
          <FileText size={12} />
          {t("today.match.prepare")}
        </Button>
        <Button size="sm" variant="outline" onClick={once(onSave)} title={t("common.save")}>
          <Bookmark size={12} />
          {t("common.save")}
        </Button>
        <Button size="sm" variant="ghost" onClick={once(onHide)} title={t("today.match.hide")}>
          <EyeOff size={12} />
          {t("today.match.hide")}
        </Button>
      </div>
    </div>
  );
}

/** Bugün: the landing screen. Everything here is read from local data; the only actions are triage buttons. */
export function TodayPage({ active, refreshKey, matching, studentMode, onOpenJob, onPrepare, onOpenSettings, onOpenTracker }: Props) {
  const t = useT();
  const [data, setData] = useState<autopilot.Today | null>(null);
  const [error, setError] = useState("");
  const [running, setRunning] = useState(false);
  const [exporting, setExporting] = useState("");
  const [progs, setProgs] = useState<ProgramItem[]>([]);
  const [progsErr, setProgsErr] = useState("");
  const [starting, setStarting] = useState(false);
  const [topN, setTopN] = useState(40);
  const [hasProvider, setHasProvider] = useState(true); // until known, promise nothing less

  // An answer asked for before a job was saved or hidden would bring it back.
  const todayReq = useLatestRequest();

  const load = useCallback(() => {
    const isLatest = todayReq.begin();
    TodayService.Get()
      .then((td) => {
        if (!isLatest()) return;
        setData(td);
        setError("");
      })
      .catch((e) => isLatest() && setError(errText(e)));
    if (studentMode)
      ProgramsService.List()
        .then((l) => {
          setProgs(upcomingPrograms(l ?? []));
          setProgsErr("");
        })
        .catch((e) => setProgsErr(errText(e)));
  }, [studentMode, todayReq]);

  useEffect(() => {
    if (!active) return;
    load();
    const timer = setInterval(load, 20000);
    return () => clearInterval(timer);
  }, [active, load, refreshKey, matching.active]); // a run that ended brought new scores

  useEffect(() => {
    if (!active) return;
    MatchService.Status()
      .then((s) => {
        setTopN(s.settings.topN);
        setHasProvider(s.hasProvider);
      })
      .catch(() => {});
  }, [active]);

  const startScoring = () => {
    setStarting(true);
    MatchService.StartUnscored()
      .catch((e) => toast(errText(e), "error"))
      .finally(() => setStarting(false));
  };

  const triage = (m: RowItem, state: string) => {
    todayReq.invalidate();
    setData((d) => 
      !d
        ? d
        : m.approx
          ? { ...d, localTotal: d.localTotal - 1, localMatches: (d.localMatches ?? []).filter((x) => x.id !== m.id) }
          : { ...d, matchTotal: d.matchTotal - 1, matches: (d.matches ?? []).filter((x) => x.id !== m.id) },
    );
    inJobOrder(m.id, () => JobService.SetUserState(m.id, state as never))
      .catch((e) => toast(errText(e), "error"))
      .finally(() => {
        load();
        emitCommand("saved-searches-changed");
      });
  };

  // RunNow only starts the funnel (it returns before the run ends); the run's
  // end arrives as the "autopilot:finished" event, emitted after the run row is
  // committed. The spinner therefore follows the real run, and the reload reads
  // committed data — no sleep guesses when the backend's writes land.
  const activeRef = useRef(active);
  activeRef.current = active;
  useEffect(() => {
    const off = Events.On(AutopilotFinished, () => {
      setRunning(false);
      // Off-screen the next activation reloads anyway (see the active effect).
      if (activeRef.current) load();
    });
    return off;
  }, [load]);

  const runNow = () => {
    setRunning(true);
    AutopilotService.RunNow()
      .then(() => toast(t("today.autopilot.running")))
      .catch((e) => {
        toast(errText(e), "error");
        setRunning(false);
      });
  };

  const exportDigest = (format: "md" | "html") => {
    setExporting(format);
    TodayService.ExportDigest(format)
      .then((r) => r.path && toast(t("today.digest.saved", { path: r.path })))
      .catch((e) => toast(errText(e), "error"))
      .finally(() => setExporting(""));
  };

  const matches: RowItem[] = (data?.matches ?? []).map((m) => ({ ...m, why: m.verdict, approx: false }));
  // Estimates fill the screen only while there is nothing better to show.
  const showApprox = !hasProvider || matches.length === 0;
  const approx: RowItem[] = showApprox
    ? (data?.localMatches ?? []).map((m) => ({ ...m, why: (m.skills ?? []).length > 0 ? t("today.approx.skills", { skills: (m.skills ?? []).join(", ") }) : "", approx: true }))
    : [];
  const total = (data?.matchTotal ?? 0) + (showApprox ? (data?.localTotal ?? 0) : 0);
  const row = (m: RowItem) => (
    <MatchRow
      key={m.id}
      m={m}
      onOpen={() => onOpenJob(m.id, m.title, m.state)}
      onSave={() => triage(m, "saved")}
      onHide={() => triage(m, "hidden")}
      onPrepare={() => onPrepare(m.id)}
    />
  );
  const dl = data?.deadlines;
  const due = [
    ...(dl?.overdue ?? []).map((it) => ({ it, late: true })),
    ...(dl?.today ?? []).map((it) => ({ it, late: false })),
    ...(dl?.week ?? []).map((it) => ({ it, late: false })),
  ];
  const since = data?.since;
  const todayLabel = fmtDate(new Date(), { weekday: "long", day: "numeric", month: "long" });

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 border-b border-grid px-6", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">{t("today.title")}</h1>
        <span className="text-[13px] text-muted">{todayLabel}</span>
        {error && <span className="text-[13px] text-risk">{error}</span>}
        <div className="ml-auto flex items-center gap-1" style={noDragStyle}>
          <span className="mr-1 text-[12px] text-muted">{t("today.digest.label")}</span>
          <Button size="sm" variant="outline" disabled={!!exporting} onClick={() => exportDigest("md")} title={t("today.digest.mdTitle")}>
            {exporting === "md" ? <Loader2 size={12} className="animate-spin" /> : <FileDown size={12} />}
            Markdown
          </Button>
          <Button size="sm" variant="outline" disabled={!!exporting} onClick={() => exportDigest("html")} title={t("today.digest.htmlTitle")}>
            {exporting === "html" ? <Loader2 size={12} className="animate-spin" /> : <FileDown size={12} />}
            HTML
          </Button>
        </div>
      </div>
      <ScrollArea className="flex-1">
        <div className="max-w-[1040px] px-6 pb-12">
          {/* The day's one big figure. */}
          <div className="flex flex-wrap items-end gap-x-10 gap-y-3 pt-6">
            <div className="flex items-end gap-3">
              <span className="text-[34px] leading-none font-[750] tracking-tight num">{data ? fmtNumber(total) : "–"}</span>
              <span className="pb-1 text-[15px] font-semibold">{matches.length === 0 && approx.length > 0 ? t("today.hero.approxLabel") : t("today.hero.label")}</span>
            </div>
            {data && (
              <dl className="flex gap-8 pb-1 text-[13px]">
                <div>
                  <dt className="text-[12px] text-muted">{t("today.hero.period")}</dt>
                  <dd>{t("today.hero.last7")}</dd>
                </div>
                <div>
                  <dt className="text-[12px] text-muted">{t("today.hero.threshold")}</dt>
                  <dd>{t("today.hero.thresholdValue", { n: data.threshold })}</dd>
                </div>
                {since && (
                  <div>
                    <dt className="text-[12px] text-muted">{t("today.since.title")}</dt>
                    <dd>{t("today.since.newJobs", { count: since.newJobs })}</dd>
                  </div>
                )}
              </dl>
            )}
          </div>

          <Section title={t("today.matches.title")}>
            {data && data.unscored > 0 && !hasProvider && <NoProviderRow data={data} onOpenSettings={onOpenSettings} />}
            {data && data.unscored > 0 && hasProvider && (
              <UnscoredRow data={data} progress={matching} topN={topN} busy={starting} onStart={startScoring} onOpenSettings={onOpenSettings} />
            )}
            {data && matches.length === 0 && approx.length === 0 && (data.hasProfile || data.unscored === 0) && (
              <Empty>
                {!data.hasProfile // nothing was compared
                  ? t(data.profileUnreadable ? "common.profileUnreadable" : "today.unscored.needProfile")
                  : !hasProvider
                  ? t("today.approx.none")
                  : data.unscored > 0
                  ? t("today.matches.noneScored")
                  : t("today.matches.none")}
              </Empty>
            )}
            {matches.map(row)}
            {approx.length > 0 && hasProvider && <Empty>{t("today.approx.untilScored")}</Empty>}
            {approx.map(row)}
          </Section>

          <Section
            title={t("today.deadlines.title")}
            right={
              <Button size="sm" variant="ghost" onClick={onOpenTracker}>
                {t("today.deadlines.openTracker")}
              </Button>
            }
          >
            {data && due.length === 0 && <Empty>{t("today.deadlines.none")}</Empty>}
            {due.map(({ it, late }) => (
              <button
                key={`${it.kind}-${it.jobId}-${it.at}`}
                type="button"
                onClick={() => onOpenJob(it.jobId, it.title, it.state)}
                title={t("today.openInInbox")}
                className={cn(rowClass, "w-full cursor-default text-left text-[13px] hover:bg-hover")}
              >
                <span className={cn("flex items-center justify-end gap-2 text-right", late ? "font-semibold text-risk" : "text-ink")}>
                  {it.kind === "deadline" ? <Hourglass size={13} className="shrink-0" /> : <CalendarClock size={13} className="shrink-0" />}
                  {whenLabel(it.at)}
                </span>
                <span className="flex min-w-0 gap-x-3 truncate">
                  <span className="font-semibold">{it.label}</span>
                  <span className="text-ink">{it.company}</span>
                  <span className="truncate text-muted">{it.title}</span>
                </span>
                <Badge tone="outline">{stateLabels[it.state] ?? it.state}</Badge>
              </button>
            ))}
          </Section>

          {studentMode && <Section title={t("today.programs.title")}>
            {progsErr && <Empty>{t("today.programs.loadError", { error: progsErr })}</Empty>}
            {!progsErr && progs.length === 0 && <Empty>{t("today.programs.none")}</Empty>}
            {progs.map(({ v, kind, days }) => (
              <div key={v.program.id} className={cn(rowClass, "text-[13px]")}>
                <span className={cn("text-right", kind === "closing" ? "font-semibold text-warning" : "text-ink")}>
                  {kind === "open" ? t("programs.status.open") : programWhen(t, days, kind === "closing")}
                </span>
                <span className="flex min-w-0 gap-x-3 truncate">
                  <span className="font-semibold">{v.program.name}</span>
                  <span className="text-muted">{v.program.company}</span>
                </span>
                <span className="flex items-center gap-1">
                  {v.window.confidence !== "verified" && <Badge tone="outline">{t("today.programs.estimated")}</Badge>}
                  <Badge tone={kind === "opens-soon" ? "outline" : "accent"}>{kind === "opens-soon" ? t("today.programs.notTracked") : t("today.programs.tracked")}</Badge>
                </span>
              </div>
            ))}
          </Section>}

          {data && <AutopilotSection st={data.autopilot} onRun={runNow} onOpenSettings={onOpenSettings} running={running} />}

          {since && (
            <Section title={t("today.since.title")}>
              <div className={cn(rowClass, "items-start text-[13px]")}>
                <span className="text-right font-semibold">{since.newJobs}</span>
                <div className="min-w-0">
                  <span>{t("today.since.newJobsLabel")}</span>
                  {(since.bySource ?? []).length > 0 && (
                    <ul className="mt-1 flex flex-wrap gap-x-5 gap-y-0.5 text-[12px]" aria-label={t("today.since.bySource")}>
                      {(since.bySource ?? []).map((s) => (
                        <li key={s.source} className="flex gap-1.5">
                          <span className="text-muted">{label(sourceLabels, s.source)}</span>
                          <span className="font-semibold">{s.count}</span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
                <span />
              </div>
              {(since.closedSaved ?? []).length > 0 ? (
                <>
                  <div className="pt-3 pb-1 text-[13px] font-semibold text-warning">{t("today.since.closedSaved")}</div>
                  {(since.closedSaved ?? []).map((c) => (
                    <button
                      key={c.id}
                      type="button"
                      onClick={() => onOpenJob(c.id, c.title, c.state)}
                      className={cn(rowClass, "w-full cursor-default text-left text-[13px] hover:bg-hover")}
                    >
                      <span className="text-right text-muted">{stateLabels[c.state] ?? c.state}</span>
                      <span className="flex min-w-0 gap-x-3 truncate">
                        <span>{c.company}</span>
                        <span className="truncate text-muted">{c.title}</span>
                      </span>
                      <span />
                    </button>
                  ))}
                </>
              ) : (
                <Empty>{t("today.since.noneClosed")}</Empty>
              )}
            </Section>
          )}
        </div>
      </ScrollArea>
    </div>
  );
}
