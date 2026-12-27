import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { Bell, BellOff, EyeOff, ExternalLink, Send, Star, Eye, Sparkles, AlertCircle, Pencil, FileText, Loader2, MessageSquareText, Building2, MoreHorizontal, Target } from "lucide-react";
import { JobService, MatchService, PipelineService, SourceService, model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Kbd } from "../../components/ui/kbd";
import { ScrollArea } from "../../components/ui/scroll-area";
import { MatchSegments } from "../../components/MatchMeter";
import { formatDate, formatDeadlineDate, relativeTime } from "../../lib/format";
import { aggregatorSources, isCustomSource, countryLabel, evidenceFieldLabels, extractionLabels, label, remoteLabels, roleLabels, seniorityLabels, sourceLabels, typeLabels } from "../../lib/labels";
import { errText } from "../../lib/errors";
import { openExternal } from "../../lib/openExternal";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { toast } from "../../lib/toast";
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
import { formatSalary } from "../../lib/salary";
import { fmtDecimal, useT } from "../../i18n";

interface Props {
  /** The inbox is on screen; followed companies and programmes may have changed meanwhile. */
  active: boolean;
  jobId: number | null;
  /** Bumped by the parent after a state change so the detail refetches. */
  version: number;
  onSetState: (id: number, state: model.UserState) => void;
  /** Open the application package screen for this job. */
  onPrepare: (id: number) => void;
  /** A match result or a hand edit changed the job: refetch the list. */
  onMatched: () => void;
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
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState("");
  const done = job.extractionStatus === "done";
  const req = job.requirements;
  const reqRows: Array<[string, string]> = [];
  if (req.classYears) reqRows.push([t("inbox.extraction.classYears"), req.classYears]);
  if (req.gpaMin > 0) reqRows.push([t("inbox.extraction.gpa"), t("inbox.extraction.gpaAtLeast", { n: fmtDecimal(req.gpaMin, 2) })]);
  if (req.graduationWindow) reqRows.push([t("inbox.extraction.graduation"), req.graduationWindow]);
  if ((req.languages ?? []).length) reqRows.push([t("inbox.extraction.languages"), (req.languages ?? []).join(", ")]);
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
    <section className="mt-6 border-t border-grid pt-4">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-[15px] font-bold">{t("inbox.extraction.title")}</h3>
        <Badge tone={done ? "success" : job.extractionStatus === "failed" ? "danger" : "outline"}>
          {extractionLabels[job.extractionStatus] ?? job.extractionStatus}
        </Badge>
        {done && job.extractedAt && <span className="text-[12px] text-subtle">{formatDate(job.extractedAt)}</span>}
        <Button size="sm" variant="ghost" className="ml-auto" active={editing} onClick={() => setEditing((v) => !v)} title={t("inbox.extraction.editTitle")}>
          <Pencil size={12} />
          {t("inbox.extraction.edit")}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={busy || job.extractionStatus === "queued"}
          onClick={run}
          title={done ? t("inbox.extraction.reextractTitle") : t("inbox.extraction.extractTitle")}
        >
          <Sparkles size={12} />
          {done ? t("inbox.extraction.reextract") : t("inbox.extraction.extract")}
        </Button>
      </div>
      {editing && <FieldsEditor job={job} onChanged={onEdited} />}
      {(error || job.extractionStatus === "failed") && (
        <div className="mt-2 flex items-start gap-1.5 text-[13px] text-risk">
          <AlertCircle size={13} className="mt-0.5 shrink-0" />
          <span className="selectable">{error || job.extractionError}</span>
        </div>
      )}
      {!done && job.extractionStatus !== "failed" && !error && (
        <p className="mt-2 text-[13px] text-muted">
          {job.extractionStatus === "queued" ? t("inbox.extraction.queued") : t("inbox.extraction.notYet")}
        </p>
      )}
      {done && (
        <div className="mt-2.5 space-y-3">
          {job.summary && <p className="selectable max-w-[72ch] text-[15px] leading-[1.55]">{job.summary}</p>}
          {skillsReq.length > 0 && (
            <div>
              <div className="mb-1 text-[12px] font-semibold text-muted">{t("inbox.extraction.skillsRequired")}</div>
              <Chips items={skillsReq} tone="accent" />
            </div>
          )}
          {skillsNice.length > 0 && (
            <div>
              <div className="mb-1 text-[12px] font-semibold text-muted">{t("inbox.extraction.skillsNice")}</div>
              <Chips items={skillsNice} tone="outline" />
            </div>
          )}
          {(reqRows.length > 0 || other.length > 0) && (
            <div>
              <div className="mb-1 text-[12px] font-semibold text-muted">{t("inbox.extraction.requirements")}</div>
              <dl className="grid grid-cols-[140px_1fr] gap-x-4 gap-y-0.5 text-[13px]">
                {reqRows.map(([k, v]) => (
                  <div key={k} className="contents">
                    <dt className="text-muted">{k}</dt>
                    <dd className="selectable">{v}</dd>
                  </div>
                ))}
              </dl>
              {other.length > 0 && (
                <ul className="selectable mt-1 list-disc space-y-0.5 pl-4 text-[13px]">
                  {other.map((o) => (
                    <li key={o}>{o}</li>
                  ))}
                </ul>
              )}
            </div>
          )}
          {reqRows.length === 0 && other.length === 0 && skillsReq.length === 0 && (
            <p className="text-[13px] text-muted">{t("inbox.extraction.nothing")}</p>
          )}
          {evidence.length > 0 && (
            <details className="text-[13px]">
              <summary className="cursor-default rounded-sm text-muted hover:text-ink">{t("inbox.extraction.evidence", { n: evidence.length })}</summary>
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

/** "More" overflow menu: rarely used job actions, kept out of the primary action row. */
function MoreMenu({ items }: { items: Array<{ label: string; icon: ReactNode; title?: string; onClick: () => void }> }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open) return;
    const away = (e: globalThis.MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (ref.current?.contains(document.activeElement)) ref.current.querySelector("button")?.focus();
      setOpen(false);
    };
    window.addEventListener("mousedown", away);
    window.addEventListener("keydown", esc);
    return () => {
      window.removeEventListener("mousedown", away);
      window.removeEventListener("keydown", esc);
    };
  }, [open]);
  return (
    <span ref={ref} className="relative">
      <Button variant="ghost" active={open} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen((o) => !o)} title={t("inbox.detail.moreTitle")}>
        <MoreHorizontal size={14} />
        {t("inbox.detail.more")}
      </Button>
      {open && (
        <div role="menu" className="anim-pop absolute top-8 left-0 z-30 w-[240px] rounded-lg border border-grid bg-sheet py-1 shadow-pop">
          {items.map((it) => (
            <button
              key={it.label}
              type="button"
              role="menuitem"
              title={it.title}
              className="flex h-8 w-full cursor-default items-center gap-2 px-3 text-left text-[13px] hover:bg-hover"
              onClick={() => {
                ref.current?.querySelector("button")?.focus(); // the item goes away; a dialog gives the focus back here
                setOpen(false);
                it.onClick();
              }}
            >
              <span className="text-muted">{it.icon}</span>
              {it.label}
            </button>
          ))}
        </div>
      )}
    </span>
  );
}

export function JobDetail({ active, jobId, version, onSetState, onPrepare, onMatched }: Props) {
  const t = useT();
  const [job, setJob] = useState<model.Job | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const [error, setError] = useState("");
  const [local, setLocal] = useState(0);
  const [dialog, setDialog] = useState<"interview" | "company" | null>(null);
  const [watchState, setWatchState] = useState<{ slug: string; watched: boolean }>({ slug: "", watched: false });
  const [watchLoadingSlug, setWatchLoadingSlug] = useState<string | null>(null);
  const [watchBusySlug, setWatchBusySlug] = useState<string | null>(null);
  const [watchError, setWatchError] = useState<{ slug: string; text: string }>({ slug: "", text: "" });
  const [watchReload, setWatchReload] = useState(0);
  const watchReq = useLatestRequest();
  // Inline "Score" next to the empty match bar (same call as the Fit section).
  const approx = job?.matchStatus === "prefiltered" || job?.matchStatus === "" ? (job.matchReasons?.local ?? 0) : 0; // no provider scored it yet
  const [scoring, setScoring] = useState(false);
  const [scoreError, setScoreError] = useState("");
  const shownJob = useRef(jobId);
  shownJob.current = jobId;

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
      .catch((e) => {
        if (!alive) return;
        setError(errText(e));
        setJob((cur) => (cur && cur.id !== jobId ? null : cur)); // never leave another job on screen
      });
    return () => {
      alive = false;
    };
  }, [jobId, version, local]);

  const watchSlug = job?.employerSlug ?? "";
  const watched = watchState.slug === watchSlug && watchState.watched;
  const watchLoading = !!watchSlug && (watchState.slug !== watchSlug || watchLoadingSlug === watchSlug);
  const watchBusy = watchBusySlug === watchSlug;
  const watchErr = watchError.slug === watchSlug ? watchError.text : "";

  useEffect(() => {
    const isLatest = watchReq.begin();
    setWatchBusySlug(null);
    setWatchError({ slug: watchSlug, text: "" });
    if (!watchSlug) {
      setWatchLoadingSlug(null);
      setWatchState({ slug: "", watched: false });
      return () => watchReq.invalidate();
    }
    setWatchLoadingSlug(watchSlug);
    SourceService.Watchlist()
      .then((list) => {
        if (!isLatest()) return;
        setWatchState({ slug: watchSlug, watched: (list ?? []).some((w) => w.slug === watchSlug) });
        setWatchLoadingSlug((cur) => (cur === watchSlug ? null : cur));
      })
      .catch((e) => {
        if (!isLatest()) return;
        setWatchState({ slug: watchSlug, watched: false });
        setWatchLoadingSlug((cur) => (cur === watchSlug ? null : cur));
        setWatchError({ slug: watchSlug, text: errText(e) });
      });
    return () => watchReq.invalidate();
  }, [watchSlug, job?.id, watchReload, active, watchReq]);

  const scoreJob = () => {
    if (!job || scoring) return;
    const here = () => shownJob.current === job.id;
    setScoring(true);
    setScoreError("");
    MatchService.Start([job.id], true, true)
      .then(onMatched)
      .catch((e) => here() && setScoreError(errText(e)))
      .finally(() => here() && setScoring(false));
  };

  // A different job starts without the previous job's scoring state.
  useEffect(() => {
    setScoreError("");
    setScoring(false);
  }, [jobId]);

  const toggleWatch = () => {
    if (!job || !job.employerSlug || watchBusy || watchLoading) return;
    const slug = job.employerSlug;
    const name = job.company || slug;
    const next = !watched;
    const isLatest = watchReq.begin();
    setWatchBusySlug(slug);
    setWatchError({ slug, text: "" });
    (next ? SourceService.WatchCompany(slug, name) : SourceService.UnwatchCompany(slug))
      .then(() => {
        if (!isLatest()) return;
        setWatchState({ slug, watched: next });
        setWatchBusySlug((cur) => (cur === slug ? null : cur));
        toast(
          next ? t("inbox.detail.following", { name }) : t("inbox.detail.unfollowed", { name }),
          next ? "success" : "info",
        );
      })
      .catch((e) => {
        if (!isLatest()) return;
        const msg = errText(e);
        setWatchBusySlug((cur) => (cur === slug ? null : cur));
        setWatchError({ slug, text: msg });
        toast(msg, "error");
      });
  };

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
        <div className="flex flex-1 items-center justify-center px-8">
          {error ? (
            <p className="max-w-[46ch] text-[13px] text-risk selectable">{t("inbox.detail.openError", { error })}</p>
          ) : (
            <div className="flex max-w-[46ch] flex-col items-start gap-2 border-l-2 border-grid pl-4">
              <span className="text-[15px] font-semibold">{t("inbox.detail.pickJob")}</span>
              <span className="flex items-center gap-4 text-[13px] text-muted">
                <span className="flex items-center gap-1">
                  <Kbd>J</Kbd>
                  <Kbd>K</Kbd> {t("inbox.detail.navigate")}
                </span>
                <span className="flex items-center gap-1">
                  <Kbd>/</Kbd> {t("inbox.detail.search")}
                </span>
              </span>
            </div>
          )}
        </div>
      </div>
    );
  }

  const saved = job.userState === "saved";
  const hidden = job.userState === "hidden";
  const extraPostings = (job.postings ?? []).filter((p) => p.url !== job.url);
  const isAggregator = aggregatorSources.includes(job.source) || isCustomSource(job.source);

  return (
    <div data-job-detail className="flex min-w-0 flex-1 flex-col bg-bg">
      {header}
      <ScrollArea ref={scrollRef} className="flex-1">
        <div className="max-w-[820px] px-8 pb-12">
          <div className="selectable pt-1">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px]">
              <span className="font-semibold">{job.company}</span>
              {job.department && <span className="text-muted">{job.department}</span>}
              {job.employerSlug && (
                <span className="inline-flex flex-wrap items-center gap-1.5">
                  <Button
                    size="sm"
                    variant="ghost"
                    active={watched}
                    disabled={watchLoading || watchBusy}
                    onClick={toggleWatch}
                    title={
                      watchLoading
                        ? t("inbox.detail.followLoading")
                        : watched
                          ? t("inbox.detail.unfollowTitle")
                          : t("inbox.detail.followTitle")
                    }
                  >
                    {watchLoading ? (
                      <>
                        <Loader2 size={12} className="animate-spin" />
                        {t("inbox.detail.followStatus")}
                      </>
                    ) : (
                      <>
                        {watched ? <BellOff size={12} /> : <Bell size={12} />}
                        {watched ? t("inbox.detail.unfollow") : t("inbox.detail.follow")}
                      </>
                    )}
                  </Button>
                  {watchErr && (
                    <span className="inline-flex items-center gap-1 text-[12px] text-risk" title={watchErr}>
                      <AlertCircle size={12} className="shrink-0" />
                      <span className="max-w-[220px] truncate selectable">{watchErr}</span>
                      <button
                        type="button"
                        className="cursor-default underline hover:text-ink"
                        onClick={() => setWatchReload((v) => v + 1)}
                      >
                        {t("inbox.detail.retry")}
                      </button>
                    </span>
                  )}
                </span>
              )}
            </div>
            <h1 className="mt-1 text-[24px] leading-tight font-[750] tracking-tight">{job.title}</h1>
            <div className="mt-1 line-clamp-3 text-[13px] text-muted" title={placeText(job)}>{placeText(job)}</div>
          </div>

          {/* The memorable thing: the segmented match bar, filling once per opened job. */}
          <div className="mt-4 flex items-center gap-4">
            {job.matchStatus === "ranked" ? (
              <>
                <MatchSegments key={job.id} score={job.matchScore} stale={job.matchStale} />
                <span className="shrink-0 text-[15px]">
                  <span className="font-bold">{Math.round(job.matchScore)}</span>
                  <span className="text-muted">{t("inbox.detail.scoreOutOf")}</span>
                </span>
              </>
            ) : (
              <>
                {approx > 0 ? (
                  <>
                    <MatchSegments key={job.id} score={approx} approx />
                    <span className="shrink-0 text-[15px]" title={t("inbox.list.approxTitle")}>
                      <span className="font-bold">~{approx}</span>
                      <span className="text-muted">{t("inbox.detail.scoreOutOf")}</span>
                    </span>
                  </>
                ) : (
                  <div aria-hidden className="h-2.5 w-full max-w-[320px] border border-dashed border-grid-strong" />
                )}
                {job.matchStatus === "filtered_out" && <span className="shrink-0 text-[13px] text-muted">{t("inbox.detail.hardFiltered")}</span>}
                <Button size="sm" variant="outline" disabled={scoring} onClick={scoreJob} title={t("inbox.detail.scoreTitle")}>
                  {scoring ? <Loader2 size={12} className="animate-spin" /> : <Target size={12} />}
                  {scoring ? t("inbox.detail.scoringNow") : job.matchStatus === "filtered_out" ? t("inbox.detail.scoreAnyway") : t("inbox.detail.score")}
                </Button>
              </>
            )}
          </div>
          {scoreError && (
            <div className="mt-1.5 flex items-start gap-1.5 text-[13px] text-risk">
              <AlertCircle size={13} className="mt-0.5 shrink-0" />
              <span className="selectable">{scoreError}</span>
            </div>
          )}

          <dl className="mt-4 grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-x-6 gap-y-2.5 text-[13px]">
            <div>
              <dt className="text-[12px] text-muted">{t("inbox.detail.type")}</dt>
              <dd>{label(typeLabels, job.employmentType)}</dd>
            </div>
            <div>
              <dt className="text-[12px] text-muted">{t("inbox.detail.workMode")}</dt>
              <dd>{label(remoteLabels, job.remote)}</dd>
            </div>
            {job.country && (
              <div>
                <dt className="text-[12px] text-muted">{t("inbox.detail.country")}</dt>
                <dd>{countryLabel(job.country)}</dd>
              </div>
            )}
            {job.roleCategory && job.roleCategory !== "other" && (
              <div>
                <dt className="text-[12px] text-muted">{t("inbox.detail.role")}</dt>
                <dd>{label(roleLabels, job.roleCategory)}</dd>
              </div>
            )}
            {job.seniority && job.seniority !== "intern" && (
              <div>
                <dt className="text-[12px] text-muted">{t("inbox.detail.seniority")}</dt>
                <dd>{label(seniorityLabels, job.seniority)}</dd>
              </div>
            )}
            <div title={isAggregator ? t("inbox.detail.aggregatorTitle") : undefined}>
              <dt className="text-[12px] text-muted">{isAggregator ? t("inbox.detail.aggregatorSource") : t("inbox.detail.source")}</dt>
              <dd>{label(sourceLabels, job.source)}</dd>
            </div>
            {job.postedAt && (
              <div>
                <dt className="text-[12px] text-muted">{t("inbox.detail.posted")}</dt>
                <dd>
                  {formatDate(job.postedAt)} <span className="text-muted">({relativeTime(job.postedAt)})</span>
                </dd>
              </div>
            )}
            <div>
              <dt className="text-[12px] text-muted">{t("inbox.detail.firstSeen")}</dt>
              <dd>{formatDate(job.firstSeenAt)}</dd>
            </div>
            {job.deadlineAt && (
              <div>
                <dt className="text-[12px] text-muted">{t("inbox.detail.deadline")}</dt>
                <dd className="font-semibold">{formatDeadlineDate(job.deadlineAt)}</dd>
              </div>
            )}
            {(job.salaryText || job.salaryMin != null) && (
              <div>
                <dt className="text-[12px] text-muted">{job.salaryMin != null ? t("inbox.detail.salary") : t("inbox.detail.pay")}</dt>
                <dd className="selectable">
                  {job.salaryMin != null ? formatSalary(job.salaryMin, job.salaryMax, job.salaryCurrency, job.salaryPeriod, job.salaryNet) : job.salaryText}
                  {job.salaryMin != null && job.salaryText && <span className="block text-[12px] text-subtle">{t("inbox.detail.inPosting", { text: job.salaryText })}</span>}
                </dd>
              </div>
            )}
          </dl>

          <div className="mt-3 flex flex-wrap items-center gap-1.5 empty:hidden">
            <ProgramBadge refreshKey={active} company={job.company} title={job.title} />
            {job.closed && <Badge tone="danger">{t("inbox.detail.closed")}</Badge>}
            {saved && <Badge tone="accent">{t("common.saved")}</Badge>}
            {hidden && <Badge tone="neutral">{t("inbox.detail.hiddenBadge")}</Badge>}
          </div>

          <QualityPanel key={`quality-${job.id}`} job={job} onChanged={() => { setLocal((v) => v + 1); onMatched(); }} />

          {/* One primary action (lacivert); the rest step back. Shortcuts s / h / o are handled by the inbox page. */}
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <Button variant="primary" onClick={() => onPrepare(job.id)} title={t("inbox.detail.prepareTitle")}>
              <FileText size={14} />
              {t("inbox.detail.prepare")}
            </Button>
            <Button variant="outline" onClick={() => openExternal(job.url)} title={t("inbox.detail.goToTitle")}>
              <ExternalLink size={14} />
              {isAggregator ? t("inbox.detail.goToSource", { source: label(sourceLabels, job.source) }) : t("inbox.detail.goTo")}
            </Button>
            {job.applyUrl && job.applyUrl !== job.url && (
              <Button variant="outline" onClick={() => openExternal(job.applyUrl)}>
                <Send size={14} />
                {t("inbox.detail.applyPage")}
              </Button>
            )}
            <Button
              variant="ghost"
              active={saved}
              onClick={() => onSetState(job.id, saved ? model.UserState.StateNew : model.UserState.StateSaved)}
              title={t("inbox.detail.saveTitle")}
            >
              <Star size={14} className={cn(saved && "fill-current")} />
              {saved ? t("common.saved") : t("common.save")}
            </Button>
            <Button
              variant="ghost"
              active={hidden}
              onClick={() => onSetState(job.id, hidden ? model.UserState.StateNew : model.UserState.StateHidden)}
              title={t("inbox.detail.hideTitle")}
            >
              {hidden ? <Eye size={14} /> : <EyeOff size={14} />}
              {hidden ? t("inbox.detail.show") : t("inbox.detail.hide")}
            </Button>
            <MoreMenu
              items={[
                { label: t("inbox.detail.interviewPrep"), icon: <MessageSquareText size={14} />, title: t("inbox.detail.interviewPrepTitle"), onClick: () => setDialog("interview") },
                { label: t("inbox.detail.company"), icon: <Building2 size={14} />, title: t("inbox.detail.companyTitle"), onClick: () => setDialog("company") },
              ]}
            />
          </div>

          <section className="mt-6 border-t border-grid pt-4">
            <h3 className="mb-2 text-[15px] font-bold">{t("inbox.detail.tracking")}</h3>
            <TrackingBox key={job.id} jobId={job.id} state={job.userState} onChanged={() => { setLocal((v) => v + 1); onMatched(); }} />
          </section>

          <MatchPanel key={`match-${job.id}`} job={job} onChanged={() => { setLocal((v) => v + 1); onMatched(); }} />
          <ExtractionPanel key={`extract-${job.id}`} job={job} onChanged={() => setLocal((v) => v + 1)} onEdited={() => { setLocal((v) => v + 1); onMatched(); }} />

          <h3 className="mt-6 border-t border-grid pt-4 pb-2 text-[15px] font-bold">{t("inbox.detail.descriptionTitle")}</h3>

          {job.descriptionHtml ? (
            <div
              className="job-html selectable"
              onClick={interceptLinks}
              // Sanitized in Go (JobService.GetJob): no scripts, styles, images or event handlers.
              dangerouslySetInnerHTML={{ __html: job.descriptionHtml }}
            />
          ) : (
            <p className="text-[13px] text-muted">{t("inbox.detail.noDescription")}</p>
          )}

          {extraPostings.length > 0 && (
            <div className="mt-6">
              <h3 className="mb-1 text-[15px] font-bold">{t("inbox.detail.otherLinks")}</h3>
              <ul className="space-y-0.5 text-[13px]">
                {extraPostings.map((p) => (
                  <li key={p.source + p.sourceId}>
                    <button
                      type="button"
                      className={cn("rounded-sm text-lacivert hover:underline cursor-default", !p.active && "line-through opacity-60")}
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
      <InterviewDialog key={`interview-${job.id}`} jobId={job.id} title={`${job.company}: ${job.title}`} language={job.language} open={dialog === "interview"} onClose={() => setDialog(null)} />
      <CompanyDialog key={`company-${job.id}`} jobId={job.id} open={dialog === "company"} onClose={() => setDialog(null)} />
    </div>
  );
}
