import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowLeft, Building2, Check, ExternalLink, FileText, FolderOpen, Loader2, MessageSquareText, Send, Sparkles, Download, Undo2 } from "lucide-react";
import { Events } from "@wailsio/runtime";
import { ApplyProgress, ApplyService, JobService, apply, model, type ApplyProgressData, type ApplyStatus } from "../../lib/api";
import { TypstInstall } from "../../components/TypstInstall";
import { Badge } from "../../components/ui/badge";
import { Tabs } from "../../components/ui/tabs";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
import { useT } from "../../i18n";
import { useFetchProgress } from "../../lib/useFetchProgress";
import { errText } from "../../lib/errors";
import { openExternal } from "../../lib/openExternal";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { toast } from "../../lib/toast";
import { cn } from "../../lib/cn";
import { useFocusBack } from "../../lib/useFocusBack";
import { CvTab } from "./CvTab";
import { LetterTab } from "./LetterTab";
import { AnswersTab } from "./AnswersTab";
import { KeywordsTab } from "./KeywordsTab";
import { AtsTab } from "./AtsTab";
import { InterviewDialog } from "../insights/InterviewDialog";
import { CompanyDialog } from "../insights/CompanyDialog";
import { ExportTab } from "./ExportTab";
import { variantLabel } from "./shared";
import { shownStatus } from "./status";

type Section = "cv" | "letter" | "answers";
type Tab = "cv" | "letter" | "answers" | "keywords" | "ats" | "export";

const statusKey = { draft: "applications.list.statusDraft", ready: "applications.list.statusReady", applied: "applications.list.statusApplied" } as const;

interface Props {
  jobId: number;
  /** The applications screen is the one shown. */
  active: boolean;
  onBack: () => void;
  /** The package went to another job: this one was merged into it meanwhile. */
  onMoved: (jobId: number) => void;
  onOpenProfile: () => void;
  onOpenSettings: () => void;
  /** The job's user_state or the application changed: lists must refetch. */
  onChanged: () => void;
}

/** Subscribes to generation progress of one job. */
function useApplyProgress(jobId: number): [ApplyProgressData | null, () => void] {
  const [p, setP] = useState<ApplyProgressData | null>(null);
  useEffect(() => {
    const off = Events.On(ApplyProgress, (ev) => {
      const d = ev.data as ApplyProgressData;
      if (d.jobId === jobId) setP(d);
    });
    return off;
  }, [jobId]);
  return [p, useCallback(() => setP(null), [])];
}

/** A package was stored for another job than it was asked for: that one took the first in. */
const WRITTEN = "vardiya:package-written";

/** Generations and rewrites in progress by job ID. They take minutes and cost money, so leaving the screen must not lose them. */
const generating = new Map<number, { promise: Promise<apply.View | null>; part: Section | "all" }>();

export function PackageScreen({ jobId, active, onBack, onMoved, onOpenProfile, onOpenSettings, onChanged }: Props) {
  const t = useT();
  const [job, setJob] = useState<model.Job | null>(null);
  const [userState, setUserState] = useState<string>();
  const [view, setView] = useState<apply.View | null | undefined>(undefined);
  const [status, setStatus] = useState<ApplyStatus | null>(null);
  const [tab, setTab] = useState<Tab>("cv");
  // Bumped per section when it is regenerated, which remounts only that tab: the
  // others keep text typed in the meantime.
  const [epochs, setEpochs] = useState({ cv: 0, letter: 0, answers: 0 });
  // Saves still waiting for their autosave debounce, registered by the tabs
  // (useDebouncedSave) under their section slot; the screen flushes them when
  // it closes and before the PDF/folder actions, which render from the stored
  // package.
  const pendingSaves = useRef<Map<string, () => Promise<unknown>>>(new Map());
  const [busy, setBusy] = useState(false);
  useFocusBack(busy);
  // The section being rewritten takes no edits: the result replaces its text.
  const [rewriting, setRewriting] = useState<Section | "all" | null>(null);
  const tRef = useRef(t);
  tRef.current = t;
  const shown = useRef(jobId);
  shown.current = jobId;
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => void (gone.current = true);
  }, []);
  const [error, setError] = useState("");
  const [msg, setMsg] = useState("");
  const [lang, setLang] = useState("");
  const [note, setNote] = useState("");
  const [dialog, setDialog] = useState<"interview" | "company" | null>(null);
  const [progress, clearProgress] = useApplyProgress(jobId);

  // Leaving the screen (or switching jobs) within the autosave delay must not drop the last edit.
  useEffect(
    () => () => {
      for (const save of pendingSaves.current.values()) save().catch((e) => toast(tRef.current("applications.pkg.editLost", { error: errText(e) }), "error"));
      pendingSaves.current.clear();
    },
    [jobId],
  );

  useEffect(() => {
    setView(undefined);
    setJob(null);
    setUserState(undefined);
    setError("");
    setMsg("");
    setBusy(false);
    setRewriting(null);
    clearProgress();
    // A generation started before the screen was left is still running: show it.
    const running = generating.get(jobId);
    if (running) run(running.promise, running.part);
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

  // The profile and the settings may have changed while another screen was open.
  const wasActive = useRef(active);
  const [visit, setVisit] = useState(0);
  const lookAgain = useCallback(() => {
    setVisit((n) => n + 1);
    ApplyService.Status().then(setStatus).catch(() => {});
    const idle = () => !generating.has(jobId) && pendingSaves.current.size === 0;
    if (idle()) ApplyService.Get(jobId).then((v) => idle() && shown.current === jobId && adopt(v)).catch(() => {});
  }, [jobId, adopt]);
  useEffect(() => {
    if (active && !wasActive.current) lookAgain();
    wasActive.current = active;
  }, [active, lookAgain]);
  // A fetch may have brought a new text or title of the posting.
  const fetching = useFetchProgress().running;
  const wasFetching = useRef(fetching);
  useEffect(() => {
    if (wasFetching.current && !fetching) lookAgain();
    wasFetching.current = fetching;
  }, [fetching, lookAgain]);
  useEffect(() => {
    const onWritten = (e: Event) => {
      if ((e as CustomEvent).detail !== jobId || generating.has(jobId) || pendingSaves.current.size > 0) return;
      ApplyService.Get(jobId).then(adopt).catch(() => {});
    };
    window.addEventListener(WRITTEN, onWritten);
    return () => window.removeEventListener(WRITTEN, onWritten);
  }, [jobId, adopt]);
  // The tracker, an answer in the mailbox and "Applied" here all move the job.
  useEffect(() => {
    let alive = true;
    JobService.GetJob(jobId)
      .then((j) => {
        if (!alive) return;
        setUserState(j.userState);
        setJob(j);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [jobId, view?.status, visit]);
  const replace = useCallback((v: apply.View | null, section?: Section) => {
    if (v) {
      setView(v);
      setEpochs((e) => (section ? { ...e, [section]: e[section] + 1 } : { cv: e.cv + 1, letter: e.letter + 1, answers: e.answers + 1 }));
      setMsg((v.warnings ?? []).filter((w) => !(v.notices ?? []).includes(w)).join(" "));
    }
  }, []);

  const run = (p: Promise<apply.View | null>, regenerated?: Section | "all") => {
    const here = () => shown.current === jobId; // the screen may show another job by then
    setBusy(true);
    setRewriting(regenerated ?? null);
    clearProgress(); // the last stage of an earlier run
    setError("");
    setMsg("");
    p.then((v) => {
      if (!here()) return;
      if (v && v.jobId !== jobId) {
        onChanged();
        if (!gone.current) onMoved(v.jobId);
        return;
      }
      regenerated ? replace(v, regenerated === "all" ? undefined : regenerated) : adopt(v);
      onChanged();
    })
      .catch((e) => here() && setError(errText(e)))
      .finally(() => {
        if (!here()) return;
        setBusy(false);
        setRewriting(null);
      });
  };

  /** Runs a model call that must survive leaving the screen. */
  const track = (call: Promise<apply.View | null>, part: Section | "all") => {
    const promise = Promise.resolve(call).finally(() => generating.delete(jobId));
    promise.then((v) => v && v.jobId !== jobId && window.dispatchEvent(new CustomEvent(WRITTEN, { detail: v.jobId })), () => {});
    promise.catch((e) => gone.current && toast(title + ": " + errText(e), "error"));
    generating.set(jobId, { promise, part });
    run(promise, part);
  };

  const generate = () => {
    if (!generating.has(jobId)) track(ApplyService.Generate(jobId, lang, note), "all");
  };

  const generateLocal = () => {
    if (!generating.has(jobId)) track(ApplyService.GenerateLocal(jobId, lang, note), "all");
  };

  /** One model call per job at a time: a second would unlock the section the first still writes. */
  const regenerate = (part: Section, note = "") => {
    if (generating.has(jobId)) return;
    // Without a provider written text stays, also what still waits for the autosave.
    const waiting = noProvider ? pendingSaves.current.get(part) : undefined;
    track(Promise.resolve(waiting?.()).then(() => ApplyService.Regenerate(jobId, part, note)), part);
  };

  const setApplication = (s: string) => run(ApplyService.SetStatus(jobId, s));
  // Marked in the tracker, the package itself may still be a draft: Go takes the job
  // back only together with a package that was marked.
  const undoApplied = () =>
    run((view?.status === "applied" ? Promise.resolve(null) : ApplyService.SetStatus(jobId, "applied")).then(() => ApplyService.SetStatus(jobId, "ready")));

  /** Runs the edits that still wait for the autosave; Go renders from the stored package. */
  const flush = async () => {
    for (const save of pendingSaves.current.values()) await save();
  };

  const savePDF = () => {
    setBusy(true);
    clearProgress();
    setError("");
    flush()
      .then(() => ApplyService.SavePDF(jobId))
      .then((path) => {
        if (path) setMsg(t("applications.pkg.pdfSaved", { path }));
        onChanged();
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const reveal = () => flush().then(() => ApplyService.RevealFolder(jobId)).catch((e) => setError(errText(e)));

  const title = job ? `${job.company}: ${job.title}` : t("applications.pkg.title");
  const j = view?.job ?? (job ? { url: job.url, applyUrl: job.applyUrl } : null);

  const shownAs = shownStatus(view?.status ?? "", userState);
  const header = (
    <div className="shrink-0">
      <div className={cn("flex items-center gap-3 px-6", headerClass)} style={dragStyle}>
        <div className="flex min-w-0 flex-1 items-center gap-3" style={noDragStyle}>
          <Button size="sm" variant="ghost" onClick={onBack} title={t("applications.pkg.back")}>
            <ArrowLeft size={13} />
            {t("applications.pkg.backLabel")}
          </Button>
          <div className="min-w-0">
            {job && <div className="truncate text-[12px] font-semibold text-muted">{job.company}</div>}
            <h1 className="selectable truncate text-[18px] leading-tight font-[750] tracking-tight">{job ? job.title : t("applications.pkg.title")}</h1>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            {view && <Badge tone={shownAs === "applied" ? "success" : shownAs === "ready" ? "accent" : "neutral"}>{shownAs in statusKey ? t(statusKey[shownAs as keyof typeof statusKey]) : shownAs}</Badge>}
            {view && <Badge tone="outline">{view.lang === "tr" ? t("applications.lang.tr") : t("applications.lang.en")}</Badge>}
            {view && <Badge tone="outline" title={t("applications.pkg.variantTitle")}>{variantLabel(view.profileVariant)}</Badge>}
            {view?.stale && <Badge tone="warning">{t("applications.pkg.stale")}</Badge>}
            {view && view.flagErrors > 0 && <Badge tone="danger">{t("applications.pkg.unverified", { count: view.flagErrors })}</Badge>}
            {view && view.flagWarns > 0 && <Badge tone="warning">{t("applications.pkg.warnings", { count: view.flagWarns })}</Badge>}
          </div>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-1.5 border-t border-grid bg-paper px-6 py-1.5">
        {job && (
          <>
            <Button size="sm" variant="ghost" onClick={() => setDialog("interview")} title={t("applications.pkg.interviewTitle")}>
              <MessageSquareText size={12} />
              {t("applications.pkg.interview")}
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setDialog("company")} title={t("applications.pkg.companyTitle")}>
              <Building2 size={12} />
              {t("applications.pkg.company")}
            </Button>
            <InterviewDialog key={`interview-${jobId}`} jobId={jobId} title={title} language={job.language} open={dialog === "interview"} onClose={() => setDialog(null)} onOpenProfile={onOpenProfile} />
            <CompanyDialog key={`company-${jobId}`} jobId={jobId} open={dialog === "company"} onClose={() => setDialog(null)} />
          </>
        )}
        {view && j?.url && (
          <Button size="sm" variant="ghost" onClick={() => openExternal(j.url)}>
            <ExternalLink size={12} />
            {t("applications.pkg.goPosting")}
          </Button>
        )}
        {view && j?.applyUrl && j.applyUrl !== j.url && (
          <Button size="sm" variant="ghost" onClick={() => openExternal(j.applyUrl)}>
            <Send size={12} />
            {t("applications.pkg.applyPage")}
          </Button>
        )}
        {view && (
          <div className="ml-auto flex items-center gap-1.5">
            <Button size="sm" variant="outline" disabled={busy} onClick={savePDF}>
              <Download size={12} />
              {t("applications.pkg.savePdf")}
            </Button>
            <Button size="sm" variant="outline" disabled={busy} onClick={reveal}>
              <FolderOpen size={12} />
              {t("applications.pkg.reveal")}
            </Button>
            {shownAs === "applied" ? (
              // Past "applied" the tracker leads: there is nothing to take back here.
              (!userState || userState === "applied") && <Button size="sm" variant="ghost" disabled={busy} onClick={undoApplied} title={t("applications.pkg.undoApplied")}>
                <Undo2 size={12} />
                {t("applications.pkg.undo")}
              </Button>
            ) : (
              <>
                {shownAs === "draft" && (
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => setApplication("ready")}>
                    <Check size={12} />
                    {t("applications.pkg.markReady")}
                  </Button>
                )}
                <Button size="sm" variant="primary" disabled={busy} onClick={() => setApplication("applied")} title={t("applications.pkg.appliedTitle")}>
                  <Check size={12} />
                  {t("applications.pkg.applied")}
                </Button>
              </>
            )}
          </div>
        )}
      </div>
    </div>
  );

  // No package yet: offer to create one.
  const noProvider = status?.hasProvider === false;
  const typstNotice = status && !status.typstOk && (
    <div className="selectable border-l-2 border-warning bg-warning/8 px-3 py-2 text-[13px]">
      <TypstInstall
        status={status}
        onStatus={(s) => {
          setStatus(s);
          setError("");
          setVisit((n) => n + 1); // renders the preview again
        }}
      />
      <button type="button" className="rounded-sm font-semibold text-lacivert underline cursor-default" onClick={onOpenSettings}>
        {t("applications.pkg.fixInSettings")}
      </button>
    </div>
  );

  if (view === null || (view === undefined && error)) {
    return (
      <div className="flex min-w-0 flex-1 flex-col">
        {header}
        <ScrollArea className="flex-1">
          <div className="max-w-[640px] space-y-4 px-6 py-8">
            <h2 className="text-[18px] font-bold">{t("applications.pkg.prepare")}</h2>
            <p className="text-[13px] text-muted">
              {t("applications.pkg.intro")}
            </p>
            {status && !status.hasProfile && (
              <div className="border-l-2 border-warning bg-warning/8 px-3 py-2 text-[13px]">
                {t(status.profileUnreadable ? "common.profileUnreadable" : "applications.pkg.emptyProfile")}{" "}
                <button type="button" className="rounded-sm font-semibold text-lacivert underline cursor-default" onClick={onOpenProfile}>
                  {t(status.profileUnreadable ? "common.openProfile" : "applications.pkg.fillProfile")}
                </button>
              </div>
            )}
            {typstNotice}
            <div className="flex items-end gap-3">
              <label className="flex flex-col gap-1">
                <span className="text-[12px] text-muted">{t("applications.pkg.language")}</span>
                <select className="h-8 rounded-sm border border-grid-strong/70 bg-field px-2 text-[13px] focus:border-lacivert" value={lang} onChange={(e) => setLang(e.target.value)}>
                  <option value="en">{t("applications.lang.en")}</option>
                  <option value="tr">{t("applications.lang.tr")}</option>
                </select>
              </label>
              <span className="pb-1.5 text-[12px] text-subtle">{t("applications.pkg.postingLang", { lang: job?.language === "tr" ? t("applications.lang.tr") : job?.language === "en" ? t("applications.lang.en") : t("applications.pkg.unknown") })}</span>
            </div>
            {noProvider && (
              <div className="border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[13px]">
                {t("applications.pkg.localHint")}{" "}
                <button type="button" className="rounded-sm font-semibold text-lacivert underline cursor-default" onClick={onOpenSettings}>
                  {t("applications.pkg.connectAi")}
                </button>
              </div>
            )}
            {!noProvider && <label className="block">
              <span className="text-[12px] text-muted">{t("applications.pkg.noteLabel")}</span>
              <TextArea rows={2} className="mt-1" value={note} placeholder={t("applications.pkg.notePlaceholder")} onChange={(e) => setNote(e.target.value)} />
            </label>}
            {error && <p className="selectable text-[13px] text-risk">{error}</p>}
            <div className="flex items-center gap-3">
              <Button variant="primary" disabled={busy || !job || (status ? !status.hasProfile : false)} onClick={noProvider ? generateLocal : generate}>
                {busy ? <Loader2 size={14} className="animate-spin" /> : noProvider ? <FileText size={14} /> : <Sparkles size={14} />}
                {noProvider ? t("applications.pkg.generateLocal") : t("applications.pkg.generate")}
              </Button>
              {!noProvider && !busy && (
                <Button variant="ghost" disabled={!job || (status ? !status.hasProfile : false)} onClick={generateLocal} title={t("applications.pkg.localHint")}>
                  {t("applications.pkg.generateLocal")}
                </Button>
              )}
              {busy && (
                <span className="flex flex-col text-[12px] text-muted">
                  <span>{progress ? `${progress.stage} (${progress.step}/${progress.total})` : t("applications.pkg.starting")}</span>
                  <span>{t("applications.pkg.mayTakeMinutes")}</span>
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
          {t("common.loading")}
        </div>
      </div>
    );
  }

  const tabs: Array<{ id: Tab; label: string; badge?: number }> = [
    { id: "cv", label: "CV", badge: (view.bulletViews ?? []).reduce((n, b) => n + (b.flags ?? []).length, 0) },
    { id: "letter", label: t("applications.letter.title"), badge: (view.letterFlags ?? []).length },
    { id: "answers", label: t("applications.answers.title"), badge: (view.answerViews ?? []).reduce((n, a) => n + (a.flags ?? []).length, 0) },
    { id: "keywords", label: t("applications.pkg.tabKeywords"), badge: (view.keywords ?? []).filter((k) => k.status === "missing").length },
    { id: "ats", label: t("applications.ats.title") },
    { id: "export", label: t("applications.pkg.tabExport") },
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
          items={tabs.map((tb) => ({
            id: tb.id,
            label: tb.label,
            // Flags to review need the user: hi-vis count.
            badge: tb.badge ? (
              <span className="rounded-xs bg-hivis px-1 text-[11px] font-semibold text-hivis-ink" title={t("applications.pkg.flagsToReview", { count: tb.badge })}>
                {tb.badge}
              </span>
            ) : undefined,
          }))}
        />
        <span className="flex-1" />
        {busy && (
          <span className="flex items-center gap-1.5 text-[12px] text-muted">
            <Loader2 size={12} className="animate-spin" />
            {progress ? `${progress.stage} (${progress.step}/${progress.total})` : t("applications.pkg.working")}
          </span>
        )}
      </div>
      {(error || msg || view.stale || (view.notices ?? []).length > 0 || typstNotice) && (
        <div className="shrink-0 space-y-1 px-6 pt-2 text-[13px]">
          {typstNotice}
          {error && <div className="selectable border-l-2 border-risk bg-risk/8 px-3 py-1.5 text-risk">{error}</div>}
          {msg && <div className="selectable border-l-2 border-lacivert bg-accent-soft px-3 py-1.5">{msg}</div>}
          {view.stale && <div className="border-l-2 border-warning bg-warning/8 px-3 py-1.5 text-warning">{t("applications.pkg.staleHint")}</div>}
          {(view.notices ?? []).map((n) => (
            <div key={n} className="selectable border-l-2 border-warning bg-warning/8 px-3 py-1.5 text-warning">{n}</div>
          ))}
        </div>
      )}
      <div className="flex min-h-0 flex-1">
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "cv" ? "flex" : "hidden")}>
          <fieldset className="contents" disabled={rewriting === "cv" || rewriting === "all"}>
            <CvTab key={"cv" + epochs.cv} pending={pendingSaves} jobId={jobId} view={view} onView={adopt} busy={busy} visit={visit} onRegenerate={() => regenerate("cv")} />
          </fieldset>
        </div>
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "letter" ? "flex" : "hidden")}>
          <fieldset className="contents" disabled={rewriting === "letter" || rewriting === "all"}>
            <LetterTab noProvider={noProvider} key={"l" + epochs.letter} pending={pendingSaves} jobId={jobId} view={view} onView={adopt} busy={busy} onRegenerate={(n) => regenerate("letter", n)} />
          </fieldset>
        </div>
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "answers" ? "flex" : "hidden")}>
          <fieldset className="contents" disabled={rewriting === "answers" || rewriting === "all"}>
            <AnswersTab noProvider={noProvider} key={"a" + epochs.answers} pending={pendingSaves} jobId={jobId} view={view} onView={adopt} busy={busy} onRegenerate={() => regenerate("answers")} />
          </fieldset>
        </div>
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "keywords" ? "flex" : "hidden")}>
          <KeywordsTab view={view} />
        </div>
        <div className={cn("min-h-0 min-w-0 flex-1", tab === "export" ? "flex" : "hidden")}>
          <ExportTab jobId={jobId} view={view} visit={visit} />
        </div>
        {tab === "ats" && (
          <div className="flex min-h-0 min-w-0 flex-1">
            <AtsTab jobId={jobId} version={`${view.updatedAt}:${visit}`} />
          </div>
        )}
      </div>
    </div>
  );
}

