import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent } from "react";
import { EyeOff, ExternalLink, Send, Star, Eye, Sparkles, AlertCircle, Pencil, FileText, MessageSquareText, Building2 } from "lucide-react";
import { JobService, PipelineService, SystemService, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Kbd } from "../../components/ui/kbd";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Separator } from "../../components/ui/separator";
import { formatDate, relativeTime } from "../../lib/format";
import { aggregatorSources, countryLabel, evidenceFieldLabels, extractionLabels, label, remoteLabels, roleLabels, seniorityLabels, sourceLabels, typeLabels } from "../../lib/labels";
import { errText } from "../../lib/errors";
import { dragStyle, headerClass } from "../../lib/platform";
import { cn } from "../../lib/cn";
import { placeText } from "./JobList";
import { MatchPanel } from "./MatchPanel";
import { FieldsEditor } from "./FieldsEditor";
import { QualityPanel } from "./QualityPanel";
import { TrackingBox } from "../tracker/TrackingBox";
import { ProgramBadge } from "../programs/ProgramBadge";
import { InterviewDialog } from "../insights/InterviewDialog";
import { CompanyDialog } from "../insights/CompanyDialog";

interface Props {
  jobId: number | null;
  /** Bumped by the parent after a state change so the detail refetches. */
  version: number;
  onSetState: (id: number, state: model.UserState) => void;
  /** Open the application package screen for this job. */
  onPrepare: (id: number) => void;
  /** A match result or a hand edit changed the job: refetch the list. */
  onMatched: () => void;
}

export function openExternal(url: string) {
  if (url) SystemService.OpenURL(url).catch((e) => console.error(e));
}

/**
 * Links inside the description must open in the system browser: letting the
 * webview navigate would replace the app with the remote page.
 */
function interceptLinks(e: MouseEvent<HTMLDivElement>) {
  const a = (e.target as HTMLElement).closest("a");
  if (!a) return;
  e.preventDefault();
  openExternal(a.getAttribute("href") ?? "");
}

function Chips({ items, tone }: { items: string[]; tone: "accent" | "outline" }) {
  return (
    <div className="flex flex-wrap gap-1">
      {items.map((s) => (
        <Badge key={s} tone={tone}>
          {s}
        </Badge>
      ))}
    </div>
  );
}

/** Extracted fields: summary, skills, requirements, evidence, status. */
function ExtractionPanel({ job, onChanged, onEdited }: { job: model.Job; onChanged: () => void; onEdited: () => void }) {
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState("");
  const done = job.extractionStatus === "done";
  const req = job.requirements;
  const reqRows: Array<[string, string]> = [];
  if (req.classYears) reqRows.push(["Sınıf", req.classYears]);
  if (req.gpaMin > 0) reqRows.push(["Not ortalaması", `en az ${req.gpaMin.toLocaleString("tr-TR")}`]);
  if (req.graduationWindow) reqRows.push(["Mezuniyet", req.graduationWindow]);
  if ((req.languages ?? []).length) reqRows.push(["Dil", (req.languages ?? []).join(", ")]);
  const other = req.other ?? [];
  const skillsReq = job.skillsRequired ?? [];
  const skillsNice = job.skillsNice ?? [];
  const evidence = job.evidence ?? [];

  const run = () => {
    setBusy(true);
    setError("");
    PipelineService.ExtractJobs([job.id], done)
      .then(onChanged)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <section className="mt-4 rounded-lg border border-border bg-panel/60 px-3.5 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-[11px] font-semibold tracking-wide text-subtle uppercase">Ayrıştırılan bilgiler</h3>
        <Badge tone={done ? "success" : job.extractionStatus === "failed" ? "danger" : "outline"}>
          {extractionLabels[job.extractionStatus] ?? job.extractionStatus}
        </Badge>
        {done && job.extractedAt && <span className="text-[11px] text-subtle">{formatDate(job.extractedAt)}</span>}
        <Button size="sm" variant="ghost" className="ml-auto" active={editing} onClick={() => setEditing((v) => !v)} title="Çıkarılan alanları elle düzelt">
          <Pencil size={12} />
          Düzenle
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={busy || job.extractionStatus === "queued"}
          onClick={run}
          title={done ? "Yeniden ayrıştır (önbellekten gelir)" : "Bu ilanı ayrıştır"}
        >
          <Sparkles size={12} />
          {done ? "Yeniden ayrıştır" : "Ayrıştır"}
        </Button>
      </div>
      {editing && <FieldsEditor job={job} onChanged={onEdited} />}
      {(error || job.extractionStatus === "failed") && (
        <div className="mt-2 flex items-start gap-1.5 text-[12px] text-danger">
          <AlertCircle size={13} className="mt-0.5 shrink-0" />
          <span className="selectable">{error || job.extractionError}</span>
        </div>
      )}
      {!done && job.extractionStatus !== "failed" && !error && (
        <p className="mt-2 text-[12px] text-subtle">
          {job.extractionStatus === "queued" ? "Sırada, birazdan hazır olur." : "Bu ilan henüz ayrıştırılmadı: yetenekler, koşullar ve özet burada görünecek."}
        </p>
      )}
      {done && (
        <div className="mt-2.5 space-y-3">
          {job.summary && <p className="selectable text-[13px] leading-relaxed">{job.summary}</p>}
          {skillsReq.length > 0 && (
            <div>
              <div className="mb-1 text-[11px] text-subtle">Aranan yetenekler</div>
              <Chips items={skillsReq} tone="accent" />
            </div>
          )}
          {skillsNice.length > 0 && (
            <div>
              <div className="mb-1 text-[11px] text-subtle">Artı olacak yetenekler</div>
              <Chips items={skillsNice} tone="outline" />
            </div>
          )}
          {(reqRows.length > 0 || other.length > 0) && (
            <div>
              <div className="mb-1 text-[11px] text-subtle">Koşullar</div>
              <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-0.5 text-[12.5px]">
                {reqRows.map(([k, v]) => (
                  <div key={k} className="contents">
                    <dt className="text-muted">{k}</dt>
                    <dd className="selectable">{v}</dd>
                  </div>
                ))}
              </dl>
              {other.length > 0 && (
                <ul className="selectable mt-1 list-disc space-y-0.5 pl-4 text-[12.5px]">
                  {other.map((o) => (
                    <li key={o}>{o}</li>
                  ))}
                </ul>
              )}
            </div>
          )}
          {reqRows.length === 0 && other.length === 0 && skillsReq.length === 0 && (
            <p className="text-[12px] text-subtle">İlanda belirgin bir koşul ya da yetenek bulunamadı.</p>
          )}
          {evidence.length > 0 && (
            <details className="text-[12px]">
              <summary className="cursor-default text-muted hover:text-fg">Kanıt alıntıları ({evidence.length})</summary>
              <ul className="mt-1.5 space-y-1">
                {evidence.map((e) => (
                  <li key={e.field} className="selectable">
                    <span className="text-subtle">{evidenceFieldLabels[e.field] ?? e.field}:</span> <q className="text-muted">{e.quote}</q>
                  </li>
                ))}
              </ul>
            </details>
          )}
        </div>
      )}
    </section>
  );
}

export function JobDetail({ jobId, version, onSetState, onPrepare, onMatched }: Props) {
  const [job, setJob] = useState<model.Job | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const [error, setError] = useState("");
  const [local, setLocal] = useState(0);
  const [dialog, setDialog] = useState<"interview" | "company" | null>(null);

  useEffect(() => {
    if (jobId == null) {
      setJob(null);
      return;
    }
    let alive = true;
    JobService.GetJob(jobId)
      .then((j) => {
        if (!alive) return;
        setJob(j);
        setError("");
      })
      .catch((e) => alive && setError(String(e)));
    return () => {
      alive = false;
    };
  }, [jobId, version, local]);

  // A newly selected job starts at the top, not where the previous one was scrolled to.
  // (Refetches of the same job keep the scroll position.)
  const shownId = job?.id;
  useLayoutEffect(() => {
    if (scrollRef.current) scrollRef.current.scrollTop = 0;
  }, [shownId]);

  const header = <div className={cn("shrink-0", headerClass)} style={dragStyle} />;

  if (jobId == null || !job) {
    return (
      <div className="flex min-w-0 flex-1 flex-col bg-bg">
        {header}
        <div className="flex flex-1 flex-col items-center justify-center gap-2 text-[13px] text-subtle">
          {error ? (
            <span className="text-danger">{error}</span>
          ) : (
            <>
              <span>Ayrıntıları görmek için bir ilan seçin</span>
              <span className="flex items-center gap-1 text-[12px]">
                <Kbd>j</Kbd>
                <Kbd>k</Kbd> gezin · <Kbd>/</Kbd> ara
              </span>
            </>
          )}
        </div>
      </div>
    );
  }

  const saved = job.userState === "saved";
  const hidden = job.userState === "hidden";
  const extraPostings = (job.postings ?? []).filter((p) => p.url !== job.url);
  const isAggregator = aggregatorSources.includes(job.source);

  return (
    <div className="flex min-w-0 flex-1 flex-col bg-bg">
      {header}
      <ScrollArea ref={scrollRef} className="flex-1">
        <div className="mx-auto max-w-[760px] px-6 pb-10">
          <div className="selectable">
            <div className="text-[12px] text-muted">
              <span className="font-medium text-fg/80">{job.company}</span>
              {job.department && <span> · {job.department}</span>}
            </div>
            <h1 className="mt-1 text-[19px] leading-snug font-semibold tracking-tight">{job.title}</h1>
            <div className="mt-1 text-[12.5px] text-muted">{placeText(job)}</div>
          </div>

          <div className="mt-3 flex flex-wrap items-center gap-1.5">
            <Badge tone={job.employmentType === "internship" ? "accent" : job.employmentType === "new_grad" ? "success" : "neutral"}>
              {label(typeLabels, job.employmentType)}
            </Badge>
            <Badge tone={job.remote === "remote" ? "warning" : "outline"}>{label(remoteLabels, job.remote)}</Badge>
            {job.country && <Badge tone="outline">{countryLabel(job.country)}</Badge>}
            {job.roleCategory && job.roleCategory !== "other" && <Badge tone="outline">{label(roleLabels, job.roleCategory)}</Badge>}
            {job.seniority && job.seniority !== "intern" && <Badge tone="outline">{label(seniorityLabels, job.seniority)}</Badge>}
            <Badge tone="outline" title={isAggregator ? "İlan bu toplayıcıdan geldi; ilana git bağlantısı kaynağın sayfasıdır" : undefined}>
              {isAggregator ? "via " : ""}
              {label(sourceLabels, job.source)}
            </Badge>
            <ProgramBadge company={job.company} title={job.title} />
            {job.closed && <Badge tone="danger">Kapandı</Badge>}
            {saved && <Badge tone="warning">Kaydedildi</Badge>}
            {hidden && <Badge tone="neutral">Gizlendi</Badge>}
          </div>

          <QualityPanel job={job} onChanged={() => { setLocal((v) => v + 1); onMatched(); }} />

          <div className="mt-4 flex flex-wrap items-center gap-2">
            <Button variant="primary" onClick={() => openExternal(job.url)}>
              <ExternalLink size={14} />
              {isAggregator ? `İlana git (${label(sourceLabels, job.source)})` : "İlana git"}
            </Button>
            {job.applyUrl && job.applyUrl !== job.url && (
              <Button variant="outline" onClick={() => openExternal(job.applyUrl)}>
                <Send size={14} />
                Başvuru sayfası
              </Button>
            )}
            <Button variant="outline" onClick={() => onPrepare(job.id)} title="CV, ön yazı ve form cevapları taslağı">
              <FileText size={14} />
              Başvuru hazırla
            </Button>
            <Button variant="outline" onClick={() => setDialog("interview")} title="Olası sorular ve profiline dayalı cevap taslakları">
              <MessageSquareText size={14} />
              Mülakat hazırlığı
            </Button>
            <Button variant="outline" onClick={() => setDialog("company")} title="Şirketin havuzdaki ilanları, geçmişin ve notların">
              <Building2 size={14} />
              Şirket
            </Button>
            <Separator vertical className="mx-1 h-5" />
            <Button
              variant="outline"
              active={saved}
              onClick={() => onSetState(job.id, saved ? model.UserState.StateNew : model.UserState.StateSaved)}
              title="Kaydet (s)"
            >
              <Star size={14} className={cn(saved && "fill-current")} />
              {saved ? "Kaydedildi" : "Kaydet"}
            </Button>
            <Button
              variant="outline"
              active={hidden}
              onClick={() => onSetState(job.id, hidden ? model.UserState.StateNew : model.UserState.StateHidden)}
              title="Gizle (h)"
            >
              {hidden ? <Eye size={14} /> : <EyeOff size={14} />}
              {hidden ? "Göster" : "Gizle"}
            </Button>
          </div>

          <section className="mt-4 rounded-lg border border-border bg-panel/60 px-3.5 py-3">
            <h3 className="mb-2 text-[11px] font-semibold tracking-wide text-subtle uppercase">Takip</h3>
            <TrackingBox jobId={job.id} onChanged={() => { setLocal((v) => v + 1); onMatched(); }} />
          </section>

          <MatchPanel job={job} onChanged={() => { setLocal((v) => v + 1); onMatched(); }} />
          <ExtractionPanel job={job} onChanged={() => setLocal((v) => v + 1)} onEdited={() => { setLocal((v) => v + 1); onMatched(); }} />

          <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[12px]">
            {job.postedAt && (
              <>
                <dt className="text-subtle">Yayın</dt>
                <dd>
                  {formatDate(job.postedAt)} <span className="text-subtle">({relativeTime(job.postedAt)})</span>
                </dd>
              </>
            )}
            <dt className="text-subtle">İlk görülme</dt>
            <dd>{formatDate(job.firstSeenAt)}</dd>
            {job.deadlineAt && (
              <>
                <dt className="text-subtle">Son başvuru</dt>
                <dd>{formatDate(job.deadlineAt)}</dd>
              </>
            )}
            {job.salaryText && (
              <>
                <dt className="text-subtle">Ücret</dt>
                <dd className="selectable">{job.salaryText}</dd>
              </>
            )}
          </dl>

          <Separator className="my-5" />

          {job.descriptionHtml ? (
            <div
              className="job-html selectable"
              onClick={interceptLinks}
              // Sanitized in Go (collect.SanitizeHTML): no scripts, styles, images or event handlers.
              dangerouslySetInnerHTML={{ __html: job.descriptionHtml }}
            />
          ) : (
            <p className="text-[13px] text-subtle">Bu ilan için açıklama yok. Ayrıntılar için ilana gidin.</p>
          )}

          {extraPostings.length > 0 && (
            <div className="mt-6">
              <h3 className="mb-1 text-[11px] font-semibold tracking-wide text-subtle uppercase">Aynı ilanın diğer bağlantıları</h3>
              <ul className="space-y-0.5 text-[12px]">
                {extraPostings.map((p) => (
                  <li key={p.source + p.sourceId}>
                    <button
                      type="button"
                      className={cn("text-accent hover:underline cursor-default", !p.active && "line-through opacity-60")}
                      onClick={() => openExternal(p.url)}
                    >
                      {p.url}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </ScrollArea>
      <InterviewDialog jobId={job.id} title={`${job.company} · ${job.title}`} open={dialog === "interview"} onClose={() => setDialog(null)} />
      <CompanyDialog jobId={job.id} open={dialog === "company"} onClose={() => setDialog(null)} />
    </div>
  );
}
