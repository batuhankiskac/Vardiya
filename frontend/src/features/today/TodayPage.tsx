import { useCallback, useEffect, useRef, useState } from "react";
import { CalendarClock, EyeOff, FileText, Hourglass, Loader2, Target, X, Bookmark, RefreshCw, FileDown } from "lucide-react";
import { AutopilotService, JobService, MatchService, TodayService, autopilot, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { cn } from "../../lib/cn";
import { errText } from "../../lib/errors";
import { formatDateTime, relativeTime } from "../../lib/format";
import { sourceLabels, stateLabels } from "../../lib/labels";
import { MatchEdge } from "../../components/MatchMeter";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { toast } from "../../lib/toast";
import { whenLabel } from "../tracker/time";
import { ProgramsService, type ProgramView } from "../programs/api";

const DAY = 24 * 3600 * 1000;
const WINDOW_DAYS = 30;

function dayDiff(date: string): number | null {
  const t = Date.parse(`${date}T00:00:00`);
  if (Number.isNaN(t)) return null;
  const now = new Date();
  return Math.round((t - new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()) / DAY);
}

interface ProgramItem {
  v: ProgramView;
  kind: "closing" | "opening" | "opens-soon";
  days: number;
}

/** Real data from the programs service: tracked programs opening or closing within 30 days, and eligible untracked ones opening soon. */
function upcomingPrograms(list: ProgramView[]): ProgramItem[] {
  const out: ProgramItem[] = [];
  for (const v of list) {
    const open = v.window.open ? dayDiff(v.window.open) : null;
    const close = v.window.close ? dayDiff(v.window.close) : null;
    const tracked = v.tracking.tracked;
    if (!tracked && v.eligibility.verdict === "no") continue;
    if (v.state === "open" && close !== null && close >= 0 && close <= WINDOW_DAYS && tracked) {
      out.push({ v, kind: "closing", days: close });
    } else if (v.state === "upcoming" && open !== null && open >= 0 && open <= WINDOW_DAYS) {
      out.push({ v, kind: tracked ? "opening" : "opens-soon", days: open });
    }
  }
  return out.sort((a, b) => a.days - b.days);
}

function inDays(d: number, verb: string): string {
  return d === 0 ? `bugün ${verb}` : d === 1 ? `yarın ${verb}` : `${d} gün sonra ${verb}`;
}

interface Props {
  /** Programs section is shown only for students / new graduates. */
  studentMode: boolean;
  active: boolean;
  /** Changes whenever a fetch/extraction run ended, so the page reloads. */
  refreshKey: string;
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
  const last = st.lastRun;
  const f = st.funnel;
  const funnel: Array<[number, string]> = [
    [f.candidate, "ayrıştırma bekliyor"],
    [f.extracting, "ayrıştırılıyor"],
    [f.ready, "puanlama bekliyor"],
    [f.rankedToday, "bugün puanlandı"],
    [f.skippedToday, "bugün elendi"],
  ];
  return (
    <Section
      title="Otomatik pilot"
      right={
        st.enabled ? (
          <Button size="sm" variant="outline" disabled={running || st.running} onClick={onRun}>
            {running || st.running ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
            Şimdi çalıştır
          </Button>
        ) : (
          <Badge tone="outline">Kapalı</Badge>
        )
      }
    >
      {!st.enabled ? (
        <div className="max-w-[72ch] py-3 text-[13px] text-muted">
          Yeni ilanları senin yerine eler, ayrıştırır ve puanlar; uygun olanlar için bildirim gönderir. Günlük çağrı sınırları vardır.{" "}
          <button type="button" className="cursor-default font-semibold text-lacivert hover:underline" onClick={onOpenSettings}>
            Ayarlar'da aç
          </button>
        </div>
      ) : (
        <>
          <UsageBar label="Bugün ayrıştırma" u={st.extract} />
          <UsageBar label="Bugün puanlama" u={st.rerank} />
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
                Son çalışma {relativeTime(last.finishedAt || last.startedAt)}: {last.summary || "yapılacak iş yoktu"}
                {last.error && <span className="ml-1 text-risk">({last.error})</span>}
              </>
            ) : (
              "Henüz çalışmadı. Bir sonraki ilan çekiminden sonra yeni ilanları işler."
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
  const [confirm, setConfirm] = useState(false);
  const n = (v: number) => v.toLocaleString("tr-TR");
  const scoring = !!progress?.active;
  return (
    <div className="border-b border-grid py-3">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <p className="min-w-0 max-w-[72ch] flex-1 text-[13px]">
          <span className="font-semibold">{n(data.unscored)} ilan henüz puanlanmadı.</span>{" "}
          {!data.hasProfile
            ? "Puanlamak için önce Profil ekranını doldur."
            : data.unscoredEligible > 0
              ? `Tercihlerine uyan ${n(data.unscoredEligible)} tanesi var.`
              : "Hiçbiri tercihlerine uymuyor; tercihlerini Profil ekranından gözden geçirebilirsin."}
        </p>
        {scoring ? (
          <span className="flex items-center gap-2 text-[13px] text-muted" role="status">
            <Loader2 size={13} className="animate-spin" />
            {progress?.phase === "rerank" ? `Puanlanıyor ${progress.reranked}/${progress.toRerank}` : progress?.phase === "prefilter" ? "Ön eleme…" : "Filtreleniyor…"}
            <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => MatchService.Cancel()} title="Durdur" aria-label="Puanlamayı durdur">
              <X size={12} />
            </Button>
          </span>
        ) : (
          data.hasProfile &&
          data.unscoredEligible > 0 &&
          !confirm && (
            <Button size="sm" variant="primary" disabled={busy} onClick={() => setConfirm(true)}>
              <Target size={12} />
              En iyi adayları puanla
            </Button>
          )
        )}
      </div>
      {confirm && !scoring && (
        <div className="mt-2 flex flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1.5 text-[13px]">
          <span>
            {n(data.unscoredEligible)} ilan yerelde elenir (ücretsiz); en iyi {topN} aday seçili sağlayıcıyla puanlanır (kota/maliyet kullanır).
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
            Onayla
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setConfirm(false)}>
            Vazgeç
          </Button>
        </div>
      )}
      {!data.autopilot.enabled && (
        <p className="mt-1.5 text-[12px] text-muted">
          Otomatik pilot kapalı, yeni ilanlar kendiliğinden puanlanmaz.{" "}
          <button type="button" className="cursor-default rounded-sm font-semibold text-lacivert hover:underline" onClick={onOpenSettings}>
            Ayarlar'da aç
          </button>
        </p>
      )}
    </div>
  );
}

function MatchRow({ m, onOpen, onSave, onHide, onPrepare }: { m: autopilot.MatchItem; onOpen: () => void; onSave: () => void; onHide: () => void; onPrepare: () => void }) {
  return (
    <div className={cn(rowClass, "relative items-start")}>
      <MatchEdge score={m.score} scored />
      <div className="flex items-center justify-end gap-2 pt-0.5">
        {m.fresh && <span className="text-[12px] font-semibold text-lacivert">Yeni</span>}
        <span className="num text-[15px] font-bold" title="Uygunluk puanı">
          {m.score}
        </span>
      </div>
      <button type="button" onClick={onOpen} className="min-w-0 cursor-default rounded-sm text-left">
        <div className="truncate text-[13px] font-semibold">{m.title}</div>
        <div className="flex min-w-0 gap-x-3 truncate text-[12px] text-muted">
          <span className="text-ink">{m.company}</span>
          {m.city && <span>{m.city}</span>}
          <span>{sourceLabels[m.source] ?? m.source}</span>
          {m.deadline && <span>Son tarih {formatDateTime(m.deadline)}</span>}
        </div>
        {m.verdict && <div className="mt-0.5 max-w-[72ch] text-[12px] text-subtle">{m.verdict}</div>}
      </button>
      <div className="flex shrink-0 items-center gap-1">
        <Button size="sm" variant="primary" onClick={onPrepare} title="Başvuru paketi hazırla">
          <FileText size={12} />
          Başvuru hazırla
        </Button>
        <Button size="sm" variant="outline" onClick={onSave} title="Kaydet">
          <Bookmark size={12} />
          Kaydet
        </Button>
        <Button size="sm" variant="ghost" onClick={onHide} title="Gizle">
          <EyeOff size={12} />
          Gizle
        </Button>
      </div>
    </div>
  );
}

/** Bugün: the landing screen. Everything here is read from local data; the only actions are triage buttons. */
export function TodayPage({ active, refreshKey, studentMode, onOpenJob, onPrepare, onOpenSettings, onOpenTracker }: Props) {
  const [data, setData] = useState<autopilot.Today | null>(null);
  const [error, setError] = useState("");
  const [running, setRunning] = useState(false);
  const [exporting, setExporting] = useState("");
  const [progs, setProgs] = useState<ProgramItem[]>([]);
  const [progsErr, setProgsErr] = useState("");
  const [matchProg, setMatchProg] = useState<model.MatchProgress | null>(null);
  const [starting, setStarting] = useState(false);
  const [topN, setTopN] = useState(40);

  const load = useCallback(() => {
    TodayService.Get()
      .then((t) => {
        setData(t);
        setError("");
      })
      .catch((e) => setError(errText(e)));
    if (studentMode)
      ProgramsService.List()
        .then((l) => {
          setProgs(upcomingPrograms(l ?? []));
          setProgsErr("");
        })
        .catch((e) => setProgsErr(errText(e)));
  }, [studentMode]);

  useEffect(() => {
    if (!active) return;
    load();
    const t = setInterval(load, 20000);
    return () => clearInterval(t);
  }, [active, load, refreshKey]);

  // Matching progress: poll while a run is active so the row shows it and the list reloads when it ends.
  const scoring = !!matchProg?.active;
  const wasScoring = useRef(false);
  useEffect(() => {
    if (!active) return;
    const poll = () =>
      MatchService.Progress()
        .then((p) => {
          // A run just ended: reload so fresh scores appear without waiting for the 20 s refresh.
          if (wasScoring.current && !p.active) load();
          wasScoring.current = p.active;
          setMatchProg(p);
        })
        .catch(() => {});
    poll();
    MatchService.GetSettings()
      .then((s) => setTopN(s.topN))
      .catch(() => {});
    const t = setInterval(poll, scoring ? 1500 : 10000);
    return () => clearInterval(t);
  }, [active, scoring, load]);

  const startScoring = () => {
    setStarting(true);
    MatchService.StartUnscored()
      .then(() => MatchService.Progress().then((p) => ((wasScoring.current = p.active), setMatchProg(p))))
      .catch((e) => toast(errText(e), "error"))
      .finally(() => setStarting(false));
  };

  const triage = (m: autopilot.MatchItem, state: string) => {
    setData((d) => (d ? { ...d, matches: (d.matches ?? []).filter((x) => x.id !== m.id) } : d));
    JobService.SetUserState(m.id, state as never)
      .catch((e) => toast(errText(e), "error"))
      .finally(load);
  };

  const runNow = () => {
    setRunning(true);
    AutopilotService.RunNow()
      .then(() => toast("Otomatik pilot çalışıyor…"))
      .catch((e) => toast(errText(e), "error"))
      .finally(() => setTimeout(() => (setRunning(false), load()), 1500));
  };

  const exportDigest = (format: "md" | "html") => {
    setExporting(format);
    TodayService.ExportDigest(format)
      .then((r) => r.path && toast(`Haftalık özet kaydedildi: ${r.path}`))
      .catch((e) => toast(errText(e), "error"))
      .finally(() => setExporting(""));
  };

  const matches = data?.matches ?? [];
  const dl = data?.deadlines;
  const due = [
    ...(dl?.overdue ?? []).map((it) => ({ it, late: true })),
    ...(dl?.today ?? []).map((it) => ({ it, late: false })),
    ...(dl?.week ?? []).map((it) => ({ it, late: false })),
  ];
  const since = data?.since;
  const todayLabel = new Intl.DateTimeFormat("tr-TR", { weekday: "long", day: "numeric", month: "long" }).format(new Date());

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center gap-3 border-b border-grid px-6", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">Bugün</h1>
        <span className="text-[13px] text-muted">{todayLabel}</span>
        {error && <span className="text-[13px] text-risk">{error}</span>}
        <div className="ml-auto flex items-center gap-1" style={noDragStyle}>
          <span className="mr-1 text-[12px] text-muted">Haftalık özeti kaydet</span>
          <Button size="sm" variant="outline" disabled={!!exporting} onClick={() => exportDigest("md")} title="Markdown dosyası olarak kaydet">
            {exporting === "md" ? <Loader2 size={12} className="animate-spin" /> : <FileDown size={12} />}
            Markdown
          </Button>
          <Button size="sm" variant="outline" disabled={!!exporting} onClick={() => exportDigest("html")} title="HTML dosyası olarak kaydet">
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
              <span className="text-[34px] leading-none font-[750] tracking-tight num">{data ? matches.length : "–"}</span>
              <span className="pb-1 text-[15px] font-semibold">yeni ve uygun ilan</span>
            </div>
            {data && (
              <dl className="flex gap-8 pb-1 text-[13px]">
                <div>
                  <dt className="text-[12px] text-muted">Dönem</dt>
                  <dd>Son 7 gün</dd>
                </div>
                <div>
                  <dt className="text-[12px] text-muted">Eşik</dt>
                  <dd>Puan {data.threshold} ve üzeri</dd>
                </div>
                {since && (
                  <div>
                    <dt className="text-[12px] text-muted">Dünden beri</dt>
                    <dd>{since.newJobs} yeni ilan</dd>
                  </div>
                )}
              </dl>
            )}
          </div>

          <Section title="Yeni ve uygun">
            {data && data.unscored > 0 && (
              <UnscoredRow data={data} progress={matchProg} topN={topN} busy={starting} onStart={startScoring} onOpenSettings={onOpenSettings} />
            )}
            {data && matches.length === 0 && (
              <Empty>
                {data.unscored > 0
                  ? "Puanlanmış ve henüz ele almadığın uygun ilan yok."
                  : "Bekleyen uygun ilan yok. Puanlanmış ve henüz ele almadığın ilanlar burada görünür; yeni ilanlar geldikçe otomatik pilot ya da Gelen Kutusu'ndaki “Eşleştir” puan verir."}
              </Empty>
            )}
            {matches.map((m) => (
              <MatchRow
                key={m.id}
                m={m}
                onOpen={() => onOpenJob(m.id, m.title, m.state)}
                onSave={() => triage(m, "saved")}
                onHide={() => triage(m, "hidden")}
                onPrepare={() => onPrepare(m.id)}
              />
            ))}
          </Section>

          <Section
            title="Bu hafta son gün"
            right={
              <Button size="sm" variant="ghost" onClick={onOpenTracker}>
                Takip'te aç
              </Button>
            }
          >
            {data && due.length === 0 && <Empty>Bu hafta son tarih ya da sonraki adım yok.</Empty>}
            {due.map(({ it, late }) => (
              <button
                key={`${it.kind}-${it.jobId}-${it.at}`}
                type="button"
                onClick={() => onOpenJob(it.jobId, it.title, it.state)}
                title="Gelen Kutusu'nda aç"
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

          {studentMode && <Section title="Açılacak programlar">
            {progsErr && <Empty>Programlar yüklenemedi: {progsErr}</Empty>}
            {!progsErr && progs.length === 0 && <Empty>Önümüzdeki 30 günde açılacak ya da kapanacak program yok.</Empty>}
            {progs.map(({ v, kind, days }) => (
              <div key={v.program.id} className={cn(rowClass, "text-[13px]")}>
                <span className={cn("text-right", kind === "closing" ? "font-semibold text-warning" : "text-ink")}>
                  {inDays(days, kind === "closing" ? "kapanıyor" : "açılıyor")}
                </span>
                <span className="flex min-w-0 gap-x-3 truncate">
                  <span className="font-semibold">{v.program.name}</span>
                  <span className="text-muted">{v.program.company}</span>
                </span>
                <span className="flex items-center gap-1">
                  {v.window.confidence !== "verified" && <Badge tone="outline">Tahmini</Badge>}
                  <Badge tone={kind === "opens-soon" ? "outline" : "accent"}>{kind === "opens-soon" ? "Takipte değil" : "Takipte"}</Badge>
                </span>
              </div>
            ))}
          </Section>}

          {data && <AutopilotSection st={data.autopilot} onRun={runNow} onOpenSettings={onOpenSettings} running={running} />}

          {since && (
            <Section title="Dünden beri">
              <div className={cn(rowClass, "items-start text-[13px]")}>
                <span className="text-right font-semibold">{since.newJobs}</span>
                <div className="min-w-0">
                  <span>yeni ilan</span>
                  {(since.bySource ?? []).length > 0 && (
                    <ul className="mt-1 flex flex-wrap gap-x-5 gap-y-0.5 text-[12px]" aria-label="Kaynağa göre">
                      {(since.bySource ?? []).map((s) => (
                        <li key={s.source} className="flex gap-1.5">
                          <span className="text-muted">{sourceLabels[s.source] ?? s.source}</span>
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
                  <div className="pt-3 pb-1 text-[13px] font-semibold text-warning">Kaydettiğin ilanlardan kapananlar</div>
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
                <Empty>Kaydettiğin ilanların hiçbiri kapanmadı.</Empty>
              )}
            </Section>
          )}
        </div>
      </ScrollArea>
    </div>
  );
}
