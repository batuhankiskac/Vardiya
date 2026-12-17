import { useCallback, useEffect, useState } from "react";
import { Bot, CalendarClock, EyeOff, FileText, Hourglass, Loader2, Bookmark, RefreshCw, FileDown, Sparkles } from "lucide-react";
import { AutopilotService, JobService, TodayService, autopilot } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { cn } from "../../lib/cn";
import { errText } from "../../lib/errors";
import { formatDateTime, relativeTime } from "../../lib/format";
import { scoreTone, sourceLabels, stateLabels } from "../../lib/labels";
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
  active: boolean;
  /** Changes whenever a fetch/extraction run ended, so the page reloads. */
  refreshKey: string;
  onOpenJob: (id: number, title: string, userState: string) => void;
  onPrepare: (id: number) => void;
  onOpenSettings: () => void;
  onOpenTracker: () => void;
}

function Card({ title, icon, right, children }: { title: string; icon: React.ReactNode; right?: React.ReactNode; children: React.ReactNode }) {
  return (
    <section className="rounded-lg border border-border bg-elevated">
      <div className="flex items-center gap-2 border-b border-border/70 px-4 py-2">
        <span className="text-muted">{icon}</span>
        <h2 className="text-[13px] font-semibold">{title}</h2>
        <div className="ml-auto flex items-center gap-2">{right}</div>
      </div>
      <div className="px-4 py-2.5">{children}</div>
    </section>
  );
}

function Empty({ children }: { children: React.ReactNode }) {
  return <p className="py-2 text-[12.5px] text-subtle">{children}</p>;
}

function UsageBar({ label, u }: { label: string; u: autopilot.Usage }) {
  const pct = u.cap > 0 ? Math.min(100, Math.round((u.used / u.cap) * 100)) : 100;
  return (
    <div className="min-w-[180px] flex-1">
      <div className="flex justify-between text-[12px]">
        <span className="text-muted">{label}</span>
        <span className="tabular-nums">
          {u.used} / {u.cap}
        </span>
      </div>
      <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-hover">
        <div className={cn("h-full rounded-full", pct >= 100 ? "bg-warning" : "bg-accent")} style={{ width: `${pct}%` }} />
      </div>
    </div>
  );
}

function AutopilotCard({ st, onRun, onOpenSettings, running }: { st: autopilot.Status; onRun: () => void; onOpenSettings: () => void; running: boolean }) {
  const last = st.lastRun;
  const f = st.funnel;
  return (
    <Card
      title="Otomatik pilot"
      icon={<Bot size={14} />}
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
        <div className="text-[12.5px] text-muted">
          Yeni ilanları senin yerine eler, ayrıştırır ve puanlar; uygun olanlar için bildirim gönderir. Günlük çağrı sınırları vardır.{" "}
          <button type="button" className="cursor-default text-accent hover:underline" onClick={onOpenSettings}>
            Ayarlar → Otomatik pilot
          </button>
        </div>
      ) : (
        <div className="space-y-3">
          <div className="flex flex-wrap gap-x-6 gap-y-2">
            <UsageBar label="Bugün ayrıştırma" u={st.extract} />
            <UsageBar label="Bugün puanlama" u={st.rerank} />
          </div>
          {st.waiting && <div className="rounded-md bg-warning/15 px-3 py-1.5 text-[12px] text-warning">{st.waiting}</div>}
          <div className="flex flex-wrap gap-1.5 text-[12px]">
            <Badge tone="neutral">{f.candidate} ayrıştırma bekliyor</Badge>
            <Badge tone="neutral">{f.extracting} ayrıştırılıyor</Badge>
            <Badge tone="neutral">{f.ready} puanlama bekliyor</Badge>
            <Badge tone="accent">{f.rankedToday} bugün puanlandı</Badge>
            <Badge tone="outline">{f.skippedToday} bugün elendi</Badge>
          </div>
          <div className="text-[12.5px] text-muted">
            {last ? (
              <>
                Son çalışma {relativeTime(last.finishedAt || last.startedAt)}: {last.summary || "yapılacak iş yoktu"}
                {last.error && <span className="ml-1 text-danger">({last.error})</span>}
              </>
            ) : (
              "Henüz çalışmadı. Bir sonraki ilan çekiminden sonra yeni ilanları işler."
            )}
          </div>
        </div>
      )}
    </Card>
  );
}

function MatchRow({ m, onOpen, onSave, onHide, onPrepare }: { m: autopilot.MatchItem; onOpen: () => void; onSave: () => void; onHide: () => void; onPrepare: () => void }) {
  return (
    <div className="flex items-start gap-3 border-b border-border/70 py-2 last:border-0">
      <Badge tone={scoreTone(m.score)} className="mt-0.5 w-9 justify-center">
        {m.score}
      </Badge>
      <button type="button" onClick={onOpen} className="min-w-0 flex-1 cursor-default text-left">
        <div className="truncate text-[13px] font-medium">
          {m.title}
          {m.fresh && <span className="ml-2 text-[11px] font-normal text-accent">yeni</span>}
        </div>
        <div className="truncate text-[12px] text-muted">
          {m.company}
          {m.city ? ` · ${m.city}` : ""} · {sourceLabels[m.source] ?? m.source}
          {m.deadline ? ` · son tarih ${formatDateTime(m.deadline)}` : ""}
        </div>
        {m.verdict && <div className="mt-0.5 text-[12px] text-subtle">{m.verdict}</div>}
      </button>
      <div className="flex shrink-0 items-center gap-1">
        <Button size="sm" variant="outline" onClick={onSave} title="Kaydet">
          <Bookmark size={12} />
          Kaydet
        </Button>
        <Button size="sm" variant="outline" onClick={onPrepare} title="Başvuru paketi hazırla">
          <FileText size={12} />
          Başvuru hazırla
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
export function TodayPage({ active, refreshKey, onOpenJob, onPrepare, onOpenSettings, onOpenTracker }: Props) {
  const [data, setData] = useState<autopilot.Today | null>(null);
  const [error, setError] = useState("");
  const [running, setRunning] = useState(false);
  const [exporting, setExporting] = useState("");
  const [progs, setProgs] = useState<ProgramItem[]>([]);
  const [progsErr, setProgsErr] = useState("");

  const load = useCallback(() => {
    TodayService.Get()
      .then((t) => {
        setData(t);
        setError("");
      })
      .catch((e) => setError(errText(e)));
    ProgramsService.List()
      .then((l) => {
        setProgs(upcomingPrograms(l ?? []));
        setProgsErr("");
      })
      .catch((e) => setProgsErr(errText(e)));
  }, []);

  useEffect(() => {
    if (!active) return;
    load();
    const t = setInterval(load, 20000);
    return () => clearInterval(t);
  }, [active, load, refreshKey]);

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
      <div className={cn("flex shrink-0 items-center gap-3 px-4", headerClass)} style={dragStyle}>
        <h1 className="text-[14px] font-semibold">Bugün</h1>
        <span className="text-[12px] text-subtle">{todayLabel}</span>
        {error && <span className="text-[12px] text-danger">{error}</span>}
        <div className="ml-auto flex items-center gap-1" style={noDragStyle}>
          <span className="mr-1 text-[12px] text-muted">Haftalık özet</span>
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
        <div className="mx-auto grid max-w-[980px] gap-4 px-6 pb-10">
          {data && <AutopilotCard st={data.autopilot} onRun={runNow} onOpenSettings={onOpenSettings} running={running} />}

          <Card
            title="Yeni uygun ilanlar"
            icon={<Sparkles size={14} />}
            right={data && <span className="text-[11.5px] text-subtle">son 7 gün · puan {data.threshold} ve üzeri</span>}
          >
            {data && matches.length === 0 && (
              <Empty>
                Bekleyen uygun ilan yok. Puanlanmış ve henüz ele almadığın ilanlar burada görünür; otomatik pilot kapalıysa Gelen Kutusu'ndan "Eşleştir" ile puan verebilirsin.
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
          </Card>

          <div className="grid gap-4 md:grid-cols-2">
            <Card
              title="Yaklaşan tarihler"
              icon={<CalendarClock size={14} />}
              right={
                <Button size="sm" variant="ghost" onClick={onOpenTracker}>
                  Takip
                </Button>
              }
            >
              {data && due.length === 0 && <Empty>Bu hafta son tarih ya da sonraki adım yok.</Empty>}
              {due.map(({ it, late }) => (
                <button
                  key={`${it.kind}-${it.jobId}-${it.at}`}
                  type="button"
                  onClick={() => onOpenJob(it.jobId, it.title, it.state)}
                  title="Gelen kutusunda aç"
                  className="flex w-full cursor-default items-center gap-2 rounded-md py-1.5 text-left text-[12.5px] hover:bg-hover"
                >
                  {it.kind === "deadline" ? <Hourglass size={13} className={late ? "text-danger" : "text-muted"} /> : <CalendarClock size={13} className={late ? "text-danger" : "text-muted"} />}
                  <span className={cn("w-[112px] shrink-0 tabular-nums", late && "text-danger")}>{whenLabel(it.at)}</span>
                  <span className="min-w-0 flex-1 truncate">
                    <span className="font-medium">{it.label}</span> <span className="text-muted">· {it.company} · {it.title}</span>
                  </span>
                  <Badge tone="outline">{stateLabels[it.state] ?? it.state}</Badge>
                </button>
              ))}
            </Card>

            <Card title="Programlar" icon={<CalendarClock size={14} />}>
              {progsErr && <Empty>{progsErr}</Empty>}
              {!progsErr && progs.length === 0 && <Empty>Önümüzdeki 30 günde açılacak ya da kapanacak program yok.</Empty>}
              {progs.map(({ v, kind, days }) => (
                <div key={v.program.id} className="flex items-center gap-2 py-1.5 text-[12.5px]">
                  <Hourglass size={13} className={kind === "closing" ? "text-warning" : "text-muted"} />
                  <span className="w-[112px] shrink-0 tabular-nums">{inDays(days, kind === "closing" ? "kapanıyor" : "açılıyor")}</span>
                  <span className="min-w-0 flex-1 truncate">
                    <span className="font-medium">{v.program.name}</span> <span className="text-muted">· {v.program.company}</span>
                  </span>
                  <Badge tone="outline">{kind === "opens-soon" ? "Takipte değil" : "Takipte"}</Badge>
                  {v.window.confidence !== "verified" && <Badge tone="outline">tahmini</Badge>}
                </div>
              ))}
            </Card>
          </div>

          <Card title="Dünden beri" icon={<RefreshCw size={14} />}>
            {since && (
              <div className="space-y-2 text-[12.5px]">
                <div>
                  <span className="font-medium">{since.newJobs}</span> yeni ilan
                  {(since.bySource ?? []).length > 0 && (
                    <span className="text-muted"> — {(since.bySource ?? []).map((s) => `${sourceLabels[s.source] ?? s.source} ${s.count}`).join(", ")}</span>
                  )}
                </div>
                {(since.closedSaved ?? []).length > 0 ? (
                  <div>
                    <div className="mb-0.5 font-medium text-warning">Kaydettiğin ilanlardan kapananlar</div>
                    {(since.closedSaved ?? []).map((c) => (
                      <button
                        key={c.id}
                        type="button"
                        onClick={() => onOpenJob(c.id, c.title, c.state)}
                        className="block w-full cursor-default truncate rounded px-1 py-0.5 text-left text-muted hover:bg-hover"
                      >
                        {c.company} · {c.title} <span className="text-subtle">({stateLabels[c.state] ?? c.state})</span>
                      </button>
                    ))}
                  </div>
                ) : (
                  <div className="text-muted">Kaydettiğin ilanların hiçbiri kapanmadı.</div>
                )}
              </div>
            )}
          </Card>
        </div>
      </ScrollArea>
    </div>
  );
}
