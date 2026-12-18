import { useCallback, useEffect, useState } from "react";
import { ArrowLeft, Building2, Check, ExternalLink, FolderOpen, Loader2, MessageSquareText, Send, Sparkles, Download, Undo2 } from "lucide-react";
import { Events } from "@wailsio/runtime";
import { ApplyProgress, ApplyService, JobService, SystemService, apply, model, type ApplyProgressData, type ApplyStatus } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Tabs } from "../../components/ui/tabs";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
import { errText } from "../../lib/errors";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { cn } from "../../lib/cn";
import { CvTab } from "./CvTab";
import { LetterTab } from "./LetterTab";
import { AnswersTab } from "./AnswersTab";
import { KeywordsTab } from "./KeywordsTab";
import { AtsTab } from "./AtsTab";
import { InterviewDialog } from "../insights/InterviewDialog";
import { CompanyDialog } from "../insights/CompanyDialog";
import { ExportTab } from "./ExportTab";
import { variantLabel } from "./shared";

type Tab = "cv" | "letter" | "answers" | "keywords" | "ats" | "export";

const open = (url: string) => url && SystemService.OpenURL(url).catch((e) => console.error(e));

const statusLabel: Record<string, string> = { draft: "Taslak", ready: "Hazır", applied: "Başvuruldu" };

interface Props {
  jobId: number;
  onBack: () => void;
  onOpenProfile: () => void;
  onOpenSettings: () => void;
  /** The job's user_state or the application changed: lists must refetch. */
  onChanged: () => void;
}

/** Subscribes to generation progress of one job. */
function useApplyProgress(jobId: number): ApplyProgressData | null {
  const [p, setP] = useState<ApplyProgressData | null>(null);
  useEffect(() => {
    const off = Events.On(ApplyProgress, (ev) => {
      const d = ev.data as ApplyProgressData;
      if (d.jobId === jobId) setP(d);
    });
    return off;
  }, [jobId]);
  return p;
}

export function PackageScreen({ jobId, onBack, onOpenProfile, onOpenSettings, onChanged }: Props) {
  const [job, setJob] = useState<model.Job | null>(null);
  const [view, setView] = useState<apply.View | null | undefined>(undefined);
  const [status, setStatus] = useState<ApplyStatus | null>(null);
  const [tab, setTab] = useState<Tab>("cv");
  const [epoch, setEpoch] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [msg, setMsg] = useState("");
  const [lang, setLang] = useState("");
  const [note, setNote] = useState("");
  const [dialog, setDialog] = useState<"interview" | "company" | null>(null);
  const progress = useApplyProgress(jobId);

  useEffect(() => {
    setView(undefined);
    setJob(null);
    setError("");
    setMsg("");
    JobService.GetJob(jobId).then((j) => {
      setJob(j);
      setLang(j.language === "tr" ? "tr" : "en");
    }).catch((e) => setError(errText(e)));
    ApplyService.Get(jobId)
      .then((v) => setView(v))
      .catch((e) => {
        setView(null);
        setError(errText(e));
      });
    ApplyService.Status().then(setStatus).catch(() => {});
  }, [jobId]);

  const adopt = useCallback((v: apply.View | null) => {
    if (v) setView(v);
  }, []);
  const replace = useCallback((v: apply.View | null) => {
    if (v) {
      setView(v);
      setEpoch((e) => e + 1);
      setMsg((v.warnings ?? []).join(" "));
    }
  }, []);

  const run = (p: Promise<apply.View | null>, replaceAll: boolean) => {
    setBusy(true);
    setError("");
    setMsg("");
    p.then((v) => {
      replaceAll ? replace(v) : adopt(v);
      onChanged();
    })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const generate = () => run(ApplyService.Generate(jobId, lang, note), true);

  const setApplication = (s: string) => run(ApplyService.SetStatus(jobId, s), false);

  const savePDF = () => {
    setBusy(true);
    setError("");
    ApplyService.SavePDF(jobId)
      .then((path) => {
        if (path) setMsg("PDF kaydedildi: " + path);
        onChanged();
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const reveal = () => ApplyService.RevealFolder(jobId).catch((e) => setError(errText(e)));

  const title = job ? `${job.company}: ${job.title}` : "Başvuru paketi";
  const j = view?.job ?? (job ? { url: job.url, applyUrl: job.applyUrl } : null);

  const header = (
    <div className="shrink-0">
      <div className={cn("flex items-center gap-3 px-6", headerClass)} style={dragStyle}>
        <div className="flex min-w-0 flex-1 items-center gap-3" style={noDragStyle}>
          <Button size="sm" variant="ghost" onClick={onBack} title="Başvuru listesine dön">
            <ArrowLeft size={13} />
            Başvurular
          </Button>
          <div className="min-w-0">
            {job && <div className="truncate text-[12px] font-semibold text-muted">{job.company}</div>}
            <h1 className="selectable truncate text-[18px] leading-tight font-[750] tracking-tight">{job ? job.title : "Başvuru paketi"}</h1>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            {view && <Badge tone={view.status === "applied" ? "success" : view.status === "ready" ? "accent" : "neutral"}>{statusLabel[view.status] ?? view.status}</Badge>}
            {view && <Badge tone="outline">{view.lang === "tr" ? "Türkçe" : "English"}</Badge>}
            {view && <Badge tone="outline" title="Bu paketin oluşturulduğu profil varyantı">{variantLabel(view.profileVariant)}</Badge>}
            {view?.stale && <Badge tone="warning">Profil değişti</Badge>}
            {view && view.flagErrors > 0 && <Badge tone="danger">{view.flagErrors} doğrulanmamış</Badge>}
            {view && view.flagWarns > 0 && <Badge tone="warning">{view.flagWarns} uyarı</Badge>}
          </div>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-1.5 border-t border-grid bg-paper px-6 py-1.5">
        {job && (
          <>
            <Button size="sm" variant="ghost" onClick={() => setDialog("interview")} title="Olası sorular ve profiline dayalı cevap taslakları">
              <MessageSquareText size={12} />
              Mülakat hazırlığı
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setDialog("company")} title="Şirketin havuzdaki ilanları, geçmişin ve notların">
              <Building2 size={12} />
              Şirket
            </Button>
            <InterviewDialog jobId={jobId} title={title} language={job.language} open={dialog === "interview"} onClose={() => setDialog(null)} onOpenProfile={onOpenProfile} />
            <CompanyDialog jobId={jobId} open={dialog === "company"} onClose={() => setDialog(null)} />
          </>
        )}
        {view && j?.url && (
          <Button size="sm" variant="ghost" onClick={() => open(j.url)}>
            <ExternalLink size={12} />
            İlana git
          </Button>
        )}
        {view && j?.applyUrl && j.applyUrl !== j.url && (
          <Button size="sm" variant="ghost" onClick={() => open(j.applyUrl)}>
            <Send size={12} />
            Başvuru sayfası
          </Button>
        )}
        {view && (
          <div className="ml-auto flex items-center gap-1.5">
            <Button size="sm" variant="outline" disabled={busy} onClick={savePDF}>
              <Download size={12} />
              PDF'i kaydet
            </Button>
            <Button size="sm" variant="outline" disabled={busy} onClick={reveal}>
              <FolderOpen size={12} />
              Klasörde göster
            </Button>
            {view.status === "applied" ? (
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => setApplication("ready")} title="Başvuruldu işaretini geri al">
                <Undo2 size={12} />
                Geri al
              </Button>
            ) : (
              <>
                {view.status === "draft" && (
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => setApplication("ready")}>
                    <Check size={12} />
                    Hazır olarak işaretle
                  </Button>
                )}
                <Button size="sm" variant="primary" disabled={busy} onClick={() => setApplication("applied")} title="Başvuruyu kendin yaptıktan sonra işaretle; uygulama hiçbir şey göndermez">
                  <Check size={12} />
                  Başvurdum
                </Button>
              </>
            )}
          </div>
        )}
      </div>
    </div>
  );

  // No package yet: offer to create one.
  if (view === null || (view === undefined && error)) {
    const typstMissing = status && !status.typstOk;
    return (
      <div className="flex min-w-0 flex-1 flex-col">
        {header}
        <ScrollArea className="flex-1">
          <div className="max-w-[640px] space-y-4 px-6 py-8">
            <h2 className="text-[18px] font-bold">Başvuru paketi hazırla</h2>
            <p className="text-[13px] text-muted">
              Profilindeki olgulardan bu ilana uygun bir tek sayfalık CV, ön yazı ve form cevapları taslağı üretilir. Her cümle bir profil olgusuna bağlanır; uydurma sayı, teknoloji ve tarihler işaretlenir.
              Hiçbir şey gönderilmez: başvuruyu sen yaparsın.
            </p>
            {status && !status.hasProfile && (
              <div className="border-l-2 border-warning bg-warning/8 px-3 py-2 text-[13px]">
                Profilin boş; paket profil olgularından üretilir.{" "}
                <button type="button" className="rounded-sm font-semibold text-lacivert underline cursor-default" onClick={onOpenProfile}>
                  Profili doldur
                </button>
              </div>
            )}
            {typstMissing && (
              <div className="selectable border-l-2 border-warning bg-warning/8 px-3 py-2 text-[13px]">
                {status!.typstError}{" "}
                <button type="button" className="rounded-sm font-semibold text-lacivert underline cursor-default" onClick={onOpenSettings}>
                  Ayarlar'da düzelt
                </button>
              </div>
            )}
            <div className="flex items-end gap-3">
              <label className="flex flex-col gap-1">
                <span className="text-[12px] text-muted">Dil</span>
                <select className="h-8 rounded-sm border border-grid-strong/70 bg-field px-2 text-[13px] focus:border-lacivert" value={lang} onChange={(e) => setLang(e.target.value)}>
                  <option value="en">English</option>
                  <option value="tr">Türkçe</option>
                </select>
              </label>
              <span className="pb-1.5 text-[12px] text-subtle">İlan dili: {job?.language === "tr" ? "Türkçe" : job?.language === "en" ? "English" : "belirsiz"}</span>
            </div>
            <label className="block">
              <span className="text-[12px] text-muted">Motivasyon notun (isteğe bağlı)</span>
              <TextArea rows={2} className="mt-1" value={note} placeholder="Ön yazıda kullanılacak, kendi cümlen. Boş bırakırsan genel bir motivasyon cümlesi yazılmaz." onChange={(e) => setNote(e.target.value)} />
            </label>
            {error && <p className="selectable text-[13px] text-risk">{error}</p>}
            <div className="flex items-center gap-3">
              <Button variant="primary" disabled={busy || !job || (status ? !status.hasProfile : false)} onClick={generate}>
                {busy ? <Loader2 size={14} className="animate-spin" /> : <Sparkles size={14} />}
                Paket oluştur
              </Button>
              {busy && (
                <span className="flex flex-col text-[12px] text-muted">
                  <span>{progress ? `${progress.stage} (${progress.step}/${progress.total})` : "Başlıyor…"}</span>
                  <span>Kaliteli modelle birkaç dakika sürebilir.</span>
                </span>
              )}
            </div>
          </div>
        </ScrollArea>
      </div>
    );
  }

  if (view === undefined) {
    return (
      <div className="flex min-w-0 flex-1 flex-col">
        {header}
        <div className="flex flex-1 items-center justify-center text-[13px] text-subtle">
          <Loader2 size={14} className="mr-2 animate-spin" />
          Yükleniyor…
        </div>
      </div>
    );
  }

  const tabs: Array<{ id: Tab; label: string; badge?: number }> = [
    { id: "cv", label: "CV", badge: (view.bulletViews ?? []).reduce((n, b) => n + (b.flags ?? []).length, 0) },
    { id: "letter", label: "Ön yazı", badge: (view.letterFlags ?? []).length },
    { id: "answers", label: "Form cevapları", badge: (view.answerViews ?? []).reduce((n, a) => n + (a.flags ?? []).length, 0) },
    { id: "keywords", label: "Eksik anahtar kelimeler", badge: (view.keywords ?? []).filter((k) => k.status === "missing").length },
    { id: "ats", label: "ATS kontrolü" },
    { id: "export", label: "Dışa aktar" },
  ];

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      {header}
      <div className="flex shrink-0 items-end gap-1 border-b border-grid px-6">
        <Tabs
          variant="inline"
          className="h-9"
          value={tab}
          onChange={setTab}
          items={tabs.map((t) => ({
            id: t.id,
            label: t.label,
            // Flags to review need the user: hi-vis count.
            badge: t.badge ? (
              <span className="rounded-xs bg-hivis px-1 text-[11px] font-semibold text-hivis-ink" title={`${t.badge} işaret gözden geçirilmeli`}>
                {t.badge}
              </span>
            ) : undefined,
          }))}
        />
        <span className="flex-1" />
        {busy && (
          <span className="flex items-center gap-1.5 text-[12px] text-muted">
            <Loader2 size={12} className="animate-spin" />
            {progress ? `${progress.stage} (${progress.step}/${progress.total})` : "Çalışıyor…"}
          </span>
        )}
      </div>
      {(error || msg || view.stale) && (
        <div className="shrink-0 space-y-1 px-6 pt-2 text-[13px]">
          {error && <div className="selectable border-l-2 border-risk bg-risk/8 px-3 py-1.5 text-risk">{error}</div>}
          {msg && <div className="selectable border-l-2 border-lacivert bg-accent-soft px-3 py-1.5">{msg}</div>}
          {view.stale && <div className="border-l-2 border-warning bg-warning/8 px-3 py-1.5 text-warning">Profilin bu paket oluşturulduktan sonra değişti. İstersen CV'yi yeniden oluştur; düzenlemelerin yeniden oluşturulan bölümde silinir.</div>}
        </div>
      )}
      <div className="flex min-h-0 flex-1">
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "cv" ? "flex" : "hidden")}>
          <CvTab key={"cv" + epoch} jobId={jobId} view={view} onView={adopt} busy={busy} onRegenerate={() => run(ApplyService.Regenerate(jobId, "cv", ""), true)} />
        </div>
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "letter" ? "flex" : "hidden")}>
          <LetterTab key={"l" + epoch} jobId={jobId} view={view} onView={adopt} busy={busy} onRegenerate={(n) => run(ApplyService.Regenerate(jobId, "letter", n), true)} />
        </div>
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "answers" ? "flex" : "hidden")}>
          <AnswersTab key={"a" + epoch} jobId={jobId} view={view} onView={adopt} busy={busy} onRegenerate={() => run(ApplyService.Regenerate(jobId, "answers", ""), true)} />
        </div>
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "keywords" ? "flex" : "hidden")}>
          <KeywordsTab view={view} />
        </div>
        {tab === "export" && (
          <div className="flex min-h-0 min-w-0 flex-1">
            <ExportTab jobId={jobId} view={view} />
          </div>
        )}
        {tab === "ats" && (
          <div className="flex min-h-0 min-w-0 flex-1">
            <AtsTab jobId={jobId} version={view.updatedAt} />
          </div>
        )}
      </div>
    </div>
  );
}

