import { useCallback, useEffect, useState, useRef } from "react";
import { AlertCircle, Loader2, MessageSquareText, RefreshCw, Sparkles, Trash2 } from "lucide-react";
import { confirmAction } from "../../lib/confirm";
import { InsightsService, interview } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { TextArea } from "../profile/fields";
import { CopyButton } from "../../components/CopyButton";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { cn } from "../../lib/cn";
import { fmtNumber, localeNames, tDynamic, useT } from "../../i18n";

/** maxAnswerLen of internal/interview: longer answers would be cut there. */
const MAX_ANSWER = 4000;
const kindLabel = (kind: string) => tDynamic(`insights.interview.kind.${kind}`, undefined, kind);

type Lang = "tr" | "en";

function LangSelect({ value, onChange, disabled }: { value: Lang; onChange: (v: Lang) => void; disabled?: boolean }) {
  const t = useT();
  return (
    <label className="flex items-center gap-1.5 text-[12px] text-muted">
      <span>{t("insights.interview.language")}</span>
      <select
        className="h-7 rounded-sm border border-grid-strong/70 bg-field px-1.5 text-[12px] focus:border-lacivert"
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value === "tr" ? "tr" : "en")}
      >
        <option value="tr">{localeNames.tr}</option>
        <option value="en">{localeNames.en}</option>
      </select>
    </label>
  );
}

function RubricView({ rubric }: { rubric: interview.Rubric }) {
  const t = useT();
  const dims: Array<{ label: string; score: number; note: string }> = [
    { label: t("insights.interview.rubric.structure"), score: rubric.structure, note: rubric.structureNote },
    { label: t("insights.interview.rubric.evidence"), score: rubric.evidence, note: rubric.evidenceNote },
    { label: t("insights.interview.rubric.result"), score: rubric.result, note: rubric.resultNote },
    { label: t("insights.interview.rubric.clarity"), score: rubric.clarity, note: rubric.clarityNote },
  ];
  return (
    <div className="space-y-1 border-t border-grid pt-1.5">
      <div className="text-[12px] font-semibold text-muted">{t("insights.interview.rubric.title")}</div>
      <div className="grid grid-cols-2 gap-x-4 gap-y-1.5">
        {dims.map((d) => (
          <div key={d.label}>
            <div className="flex items-center gap-1.5 text-[12px]">
              <span className="font-semibold">{d.label}</span>
              <span className="flex items-center gap-0.5" aria-label={`${d.score}/5`}>
                {[1, 2, 3, 4, 5].map((n) => (
                  <span key={n} className={cn("h-1.5 w-1.5 rounded-full", n <= d.score ? "bg-lacivert" : "bg-grid-strong/40")} />
                ))}
              </span>
              <span className="text-muted">{d.score}/5</span>
            </div>
            {d.note && <p className="text-[12px] text-muted">{d.note}</p>}
          </div>
        ))}
      </div>
    </div>
  );
}

function AskSection({ ask }: { ask: string[] }) {
  const t = useT();
  if (ask.length === 0) return null;
  return (
    <section className="border-t border-grid pt-3">
      <div className="mb-1.5 flex items-center gap-2">
        <h3 className="text-[13px] font-bold">{t("insights.interview.ask.title")}</h3>
        <span className="text-[12px] text-muted">{t("insights.interview.ask.hint")}</span>
        <span className="flex-1" />
        <CopyButton text={ask.join("\n")} label={t("insights.interview.ask.copyAll")} />
      </div>
      <ul className="space-y-1">
        {ask.map((s, i) => (
          <li key={i} className="flex items-start gap-2 text-[13px]">
            <span className="mt-[1px] shrink-0 text-muted">{i + 1}.</span>
            <span className="selectable min-w-0 flex-1 leading-snug">{s}</span>
            <CopyButton text={s} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function Outline({ q, facts }: { q: interview.Question; facts: Record<string, string | undefined> }) {
  const t = useT();
  if (!q.grounded || !q.star) {
    return (
      <div className="border-l-2 border-warning bg-warning/8 px-3 py-2 text-[13px]">
        <div className="font-semibold text-warning">{t("insights.interview.outline.ungrounded")}</div>
        <p className="selectable mt-0.5 text-fg/90">{q.prepare}</p>
      </div>
    );
  }
  const rows: Array<[string, string]> = [
    [t("insights.interview.outline.situation"), q.star.situation],
    [t("insights.interview.outline.task"), q.star.task],
    [t("insights.interview.outline.action"), q.star.action],
    [t("insights.interview.outline.result"), q.star.result],
  ];
  return (
    <div className="border-l-2 border-lacivert py-1 pl-3">
      <div className="mb-1 text-[13px] font-bold">{t("insights.interview.outline.title")}</div>
      <dl className="grid grid-cols-[3.5rem_1fr] gap-x-3 gap-y-1 text-[13px]">
        {rows
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-muted">{k}</dt>
              <dd className="selectable">{v}</dd>
            </div>
          ))}
      </dl>
      <div className="mt-2 flex flex-wrap items-center gap-1.5 border-t border-grid pt-2 text-[12px] text-muted">
        <span>{t("insights.interview.outline.facts")}</span>
        {(q.factIds ?? []).map((id) => (
          <Badge key={id} tone="accent" title={facts[id] ?? ""}>
            {id}
          </Badge>
        ))}
      </div>
      <ul className="mt-1 space-y-0.5 text-[12px] text-subtle">
        {(q.factIds ?? []).map((id) => (
          <li key={id} className="selectable">
            <span className="text-muted">[{id}]</span> {facts[id]}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Feedback calls in progress by job and question, and the cards on screen: closing the dialog must not lose a paid call. */
const reviewing = new Map<string, Promise<interview.Prep | null>>();
const shownCards = new Set<string>();

function QuestionCard({ jobId, q, facts, practice, onPrep, drafts }: { drafts: Record<string, string>; jobId: number; q: interview.Question; facts: Record<string, string | undefined>; practice: boolean; onPrep: (p: interview.Prep) => void }) {
  const t = useT();
  const [text, setText] = useState(drafts[q.id] ?? q.answer);
  const [showOutline, setShowOutline] = useState(!practice);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  useEffect(() => setShowOutline(!practice), [practice]);
  // Text typed while the answer was being saved stays.
  const saved = useRef(q.answer);
  useEffect(() => {
    const before = saved.current;
    saved.current = q.answer;
    setText((cur) => (cur === before || cur.trim() === q.answer ? q.answer : cur));
  }, [q.answer]);
  useEffect(() => {
    if (text.trim() === q.answer) delete drafts[q.id];
    else drafts[q.id] = text;
  }, [text, q.id, q.answer, drafts]);
  const dirty = text.trim() !== q.answer;
  const fb = q.feedback;

  const run = (what: string, p: Promise<interview.Prep | null>) => {
    setBusy(what);
    setError("");
    p.then((r) => r && onPrep(r))
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(""));
  };

  const card = `${jobId}:${q.id}`;
  useEffect(() => {
    shownCards.add(card);
    const running = reviewing.get(card);
    if (running) run("fb", running);
    return () => void shownCards.delete(card);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [card]);
  const length = [...text.trim()].length;
  const review = () => {
    if (reviewing.has(card)) return;
    const p = Promise.resolve(InsightsService.InterviewFeedback(jobId, q.id)).finally(() => reviewing.delete(card));
    p.catch((e) => !shownCards.has(card) && toast(t("insights.interview.feedback") + ": " + errText(e), "error"));
    reviewing.set(card, p);
    run("fb", p);
  };

  return (
    <li className="space-y-2 border-t border-grid pt-3">
      <div className="flex flex-wrap items-center gap-1.5">
        <Badge tone={q.kind === "technical" ? "accent" : q.kind === "behavioral" ? "success" : "neutral"}>{kindLabel(q.kind)}</Badge>
        {q.skill && <Badge tone="outline">{q.skill}</Badge>}
        {q.answer && <Badge tone="outline">{t("insights.interview.answered")}</Badge>}
      </div>
      <p className="selectable text-[15px] leading-snug font-semibold">{q.text}</p>
      {q.why && <p className="selectable text-[12px] text-muted">{q.why}</p>}
      {showOutline ? (
        <Outline q={q} facts={facts} />
      ) : (
        <Button size="sm" variant="ghost" onClick={() => setShowOutline(true)}>
          {t("insights.interview.showOutline")}
        </Button>
      )}
      <div>
        <TextArea rows={3} aria-label={q.text} value={text} placeholder={t("insights.interview.answerPlaceholder")} onChange={(e) => setText(e.target.value)} />
        <div className="mt-1.5 flex items-center gap-2">
          <Button size="sm" variant="outline" disabled={!!busy || !dirty || length > MAX_ANSWER} onClick={() => run("save", InsightsService.SaveInterviewAnswer(jobId, q.id, text))}>
            {busy === "save" && <Loader2 size={12} className="animate-spin" />}
            {t("common.save")}
          </Button>
          <Button size="sm" variant="outline" disabled={!!busy || dirty || !q.answer} onClick={review} title={t("insights.interview.feedbackTitle")}>
            {busy === "fb" ? <Loader2 size={12} className="animate-spin" /> : <Sparkles size={12} />}
            {t("insights.interview.feedback")}
          </Button>
          {length > MAX_ANSWER ? (
            <span className="text-[12px] text-risk">{t("insights.interview.answerTooLong", { n: fmtNumber(length), max: fmtNumber(MAX_ANSWER) })}</span>
          ) : (
            dirty && <span className="text-[12px] text-subtle">{t("insights.interview.unsaved")}</span>
          )}
        </div>
      </div>
      {error && (
        <div className="flex items-start gap-1.5 text-[13px] text-risk">
          <AlertCircle size={13} className="mt-0.5 shrink-0" />
          <span className="selectable">{error}</span>
        </div>
      )}
      {fb && (
        <div className="selectable space-y-1 border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[13px]">
          <p className="font-semibold">{fb.summary}</p>
          {fb.rubric && <RubricView rubric={fb.rubric} />}
          {(fb.strengths ?? []).map((s, i) => (
            <p key={"s" + i} className="text-success">
              + {s}
            </p>
          ))}
          {(fb.improve ?? []).map((s, i) => (
            <p key={"i" + i}>– {s}</p>
          ))}
          {(fb.unsupported ?? []).map((s, i) => (
            <p key={"u" + i} className="text-warning">
              {t("insights.interview.unsupported", { text: s })}
            </p>
          ))}
        </div>
      )}
    </li>
  );
}

interface Props {
  jobId: number;
  title: string;
  open: boolean;
  onClose: () => void;
  onOpenProfile?: () => void;
  /** Posting language; the default generation language follows it. */
  language?: string;
}

// Unsaved answers by question, kept while the dialog is closed or another job is open.
const draftsByJob = new Map<number, { current: Record<string, string> }>();
function draftsOf(jobId: number) {
  let d = draftsByJob.get(jobId);
  if (!d) draftsByJob.set(jobId, (d = { current: {} }));
  return d;
}

/** Generations in progress by job ID: they take minutes, so another job or screen must not hide them. */
const generating = new Map<number, Promise<interview.Prep | null>>();

/** Interview prep of one job: questions, grounded outlines, practice. */
export function InterviewDialog({ jobId, title, open, onClose, onOpenProfile, language }: Props) {
  const t = useT();
  const [prep, setPrep] = useState<interview.Prep | null | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [practice, setPractice] = useState(false);
  const drafts = draftsOf(jobId);
  // The questions take minutes: a failure after the dialog was closed is still told.
  const visible = useRef(open);
  useEffect(() => {
    visible.current = open;
    return () => void (visible.current = false);
  }, [open]);
  const [lang, setLang] = useState<Lang>(language === "tr" ? "tr" : "en");

  const follow = useCallback((p: Promise<interview.Prep | null>) => {
    setBusy(true);
    p.then(setPrep)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  }, []);

  useEffect(() => {
    if (!open) return;
    setPrep(undefined);
    setError("");
    setLang(language === "tr" ? "tr" : "en");
    InsightsService.Interview(jobId)
      .then((p) => {
        setPrep(p);
        if (p?.language === "tr" || p?.language === "en") setLang(p.language);
      })
      .catch((e) => {
        setPrep(null);
        setError(errText(e));
      });
    const running = generating.get(jobId);
    if (running) follow(running);
  }, [open, jobId, language, follow]);

  const generate = useCallback(
    async (force: boolean) => {
      if (force && !(await confirmAction(t("insights.interview.confirmRegenerate"), t("common.continue")))) return;
      if (generating.has(jobId)) return;
      setError("");
      const p = Promise.resolve(InsightsService.GenerateInterview(jobId, force, lang))
        .then((r) => {
          drafts.current = {}; // they belong to the replaced questions
          return r;
        })
        .finally(() => generating.delete(jobId));
      p.catch((e) => !visible.current && toast(t("insights.interview.title", { title }) + ": " + errText(e), "error"));
      generating.set(jobId, p);
      follow(p);
    },
    [jobId, lang, t, drafts, title, follow],
  );

  const remove = useCallback(async () => {
    if (!(await confirmAction(t("insights.interview.confirmDelete"), t("common.delete")))) return;
    setBusy(true);
    setError("");
    InsightsService.DeleteInterview(jobId)
      .then(() => {
        drafts.current = {};
        setPrep(null);
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  }, [jobId, t, drafts]);

  const questions = prep?.questions ?? [];
  const answered = questions.filter((q) => q.answer).length;
  const ask = prep?.ask ?? [];

  return (
    <Dialog open={open} title={t("insights.interview.title", { title })} onClose={onClose} className="w-[820px]">
      <div className="max-h-[68vh] space-y-3 overflow-y-auto pr-1">
        {prep === undefined && !error && (
          <div className="flex items-center gap-2 py-6 text-[13px] text-subtle">
            <Loader2 size={14} className="animate-spin" />
            {t("common.loading")}
          </div>
        )}
        {error && (
          <div className="flex items-start gap-1.5 text-[13px] text-risk">
            <AlertCircle size={13} className="mt-0.5 shrink-0" />
            <span className="selectable">
              {error}
              {onOpenProfile && /profil/i.test(error) && (
                <>
                  {" "}
                  <button type="button" className="rounded-sm font-semibold text-lacivert underline cursor-default" onClick={() => { onClose(); onOpenProfile(); }}>
                    {t("insights.interview.goProfile")}
                  </button>
                </>
              )}
            </span>
          </div>
        )}
        {prep === null && (
          <div className="space-y-3 py-2">
            <p className="text-[13px] text-muted">
              {t("insights.interview.intro")}
            </p>
            <p className="text-[12px] text-subtle">{t("insights.interview.introHint")}</p>
            <div className="flex flex-wrap items-center gap-3">
              <Button variant="primary" disabled={busy} onClick={() => generate(false)}>
                {busy ? <Loader2 size={14} className="animate-spin" /> : <MessageSquareText size={14} />}
                {t("insights.interview.generate")}
              </Button>
              <LangSelect value={lang} onChange={setLang} disabled={busy} />
              {busy && <span className="text-[12px] text-muted">{t("insights.interview.slow")}</span>}
            </div>
          </div>
        )}
        {prep && (
          <>
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[12px] text-muted">
                {t("insights.interview.counts", { questions: questions.length, answered })}
              </span>
              {prep.stale && <Badge tone="warning">{t(prep.postingChanged ? "insights.interview.postingChanged" : "insights.plans.profileChanged")}</Badge>}
              <span className="flex-1" />
              <Button size="sm" variant="outline" active={practice} onClick={() => setPractice((v) => !v)} title={t("insights.interview.practiceTitle")}>
                {t("insights.interview.practice")}
              </Button>
              <LangSelect value={lang} onChange={setLang} disabled={busy} />
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => generate(true)} title={t("insights.interview.regenerateTitle")}>
                {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
                {t("insights.plans.regenerate")}
              </Button>
              <Button size="sm" variant="ghost" disabled={busy} onClick={remove} title={t("insights.interview.deleteTitle")}>
                <Trash2 size={12} />
                {t("common.delete")}
              </Button>
            </div>
            <p className="border-l-2 border-warning bg-warning/8 px-3 py-1.5 text-[12px] text-warning">{prep.disclaimer}</p>
            {/* New questions replace these: no answers meanwhile. */}
            <fieldset className="contents" disabled={busy}>
            <ul className={cn("space-y-3", busy && "opacity-60")}>
              {questions.map((q) => (
                <QuestionCard key={q.id} jobId={jobId} q={q} facts={prep.facts ?? {}} practice={practice} onPrep={setPrep} drafts={drafts.current} />
              ))}
            </ul>
            </fieldset>
            <AskSection ask={ask} />
          </>
        )}
      </div>
    </Dialog>
  );
}
