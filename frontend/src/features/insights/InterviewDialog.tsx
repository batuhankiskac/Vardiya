import { useCallback, useEffect, useState } from "react";
import { AlertCircle, Loader2, MessageSquareText, RefreshCw, Sparkles, Trash2 } from "lucide-react";
import { InsightsService, interview } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { TextArea } from "../profile/fields";
import { CopyButton } from "../../components/CopyButton";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";

const kindLabels: Record<string, string> = { technical: "Mesleki", behavioral: "Davranışsal", company: "Şirket / rol" };

type Lang = "tr" | "en";

function LangSelect({ value, onChange, disabled }: { value: Lang; onChange: (v: Lang) => void; disabled?: boolean }) {
  return (
    <label className="flex items-center gap-1.5 text-[12px] text-muted">
      <span>Dil</span>
      <select
        className="h-7 rounded-sm border border-grid-strong/70 bg-field px-1.5 text-[12px] focus:border-lacivert"
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value === "tr" ? "tr" : "en")}
      >
        <option value="tr">Türkçe</option>
        <option value="en">English</option>
      </select>
    </label>
  );
}

function RubricView({ rubric }: { rubric: interview.Rubric }) {
  const dims: Array<{ label: string; score: number; note: string }> = [
    { label: "Yapı (STAR)", score: rubric.structure, note: rubric.structureNote },
    { label: "Kanıt", score: rubric.evidence, note: rubric.evidenceNote },
    { label: "Sonuç", score: rubric.result, note: rubric.resultNote },
    { label: "Netlik", score: rubric.clarity, note: rubric.clarityNote },
  ];
  return (
    <div className="space-y-1 border-t border-grid pt-1.5">
      <div className="text-[12px] font-semibold text-muted">Değerlendirme</div>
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
  if (ask.length === 0) return null;
  return (
    <section className="border-t border-grid pt-3">
      <div className="mb-1.5 flex items-center gap-2">
        <h3 className="text-[13px] font-bold">Sorulacak sorular</h3>
        <span className="text-[12px] text-muted">Mülakatta sen sor</span>
        <span className="flex-1" />
        <CopyButton text={ask.join("\n")} label="Tümünü kopyala" />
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
  if (!q.grounded || !q.star) {
    return (
      <div className="border-l-2 border-warning bg-warning/8 px-3 py-2 text-[13px]">
        <div className="font-semibold text-warning">Profilinde bu soruyu destekleyen bir olgu yok</div>
        <p className="selectable mt-0.5 text-fg/90">{q.prepare}</p>
      </div>
    );
  }
  const rows: Array<[string, string]> = [
    ["Durum", q.star.situation],
    ["Görev", q.star.task],
    ["Eylem", q.star.action],
    ["Sonuç", q.star.result],
  ];
  return (
    <div className="border-l-2 border-lacivert py-1 pl-3">
      <div className="mb-1 text-[13px] font-bold">Cevap taslağı (STAR)</div>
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
        <span>Dayandığı olgular:</span>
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

function QuestionCard({ jobId, q, facts, practice, onPrep }: { jobId: number; q: interview.Question; facts: Record<string, string | undefined>; practice: boolean; onPrep: (p: interview.Prep) => void }) {
  const [text, setText] = useState(q.answer);
  const [showOutline, setShowOutline] = useState(!practice);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  useEffect(() => setShowOutline(!practice), [practice]);
  useEffect(() => setText(q.answer), [q.answer]);
  const dirty = text.trim() !== q.answer;
  const fb = q.feedback;

  const run = (what: string, p: Promise<interview.Prep | null>) => {
    setBusy(what);
    setError("");
    p.then((r) => r && onPrep(r))
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(""));
  };

  return (
    <li className="space-y-2 border-t border-grid pt-3">
      <div className="flex flex-wrap items-center gap-1.5">
        <Badge tone={q.kind === "technical" ? "accent" : q.kind === "behavioral" ? "success" : "neutral"}>{kindLabels[q.kind] ?? q.kind}</Badge>
        {q.skill && <Badge tone="outline">{q.skill}</Badge>}
        {q.answer && <Badge tone="outline">Cevaplandı</Badge>}
      </div>
      <p className="selectable text-[15px] leading-snug font-semibold">{q.text}</p>
      {q.why && <p className="selectable text-[12px] text-muted">{q.why}</p>}
      {showOutline ? (
        <Outline q={q} facts={facts} />
      ) : (
        <Button size="sm" variant="ghost" onClick={() => setShowOutline(true)}>
          Taslağı göster
        </Button>
      )}
      <div>
        <TextArea rows={3} value={text} placeholder="Cevabını buraya yaz (pratik). Kaydedilir, geri bildirim isteğe bağlıdır." onChange={(e) => setText(e.target.value)} />
        <div className="mt-1.5 flex items-center gap-2">
          <Button size="sm" variant="outline" disabled={!!busy || !dirty} onClick={() => run("save", InsightsService.SaveInterviewAnswer(jobId, q.id, text))}>
            {busy === "save" && <Loader2 size={12} className="animate-spin" />}
            Kaydet
          </Button>
          <Button size="sm" variant="outline" disabled={!!busy || dirty || !q.answer} onClick={() => run("fb", InsightsService.InterviewFeedback(jobId, q.id))} title="Kaydedilmiş cevabı modele değerlendirt">
            {busy === "fb" ? <Loader2 size={12} className="animate-spin" /> : <Sparkles size={12} />}
            Geri bildirim al
          </Button>
          {dirty && <span className="text-[12px] text-subtle">Kaydedilmemiş değişiklik var</span>}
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
              ! Profilinle desteklenmiyor: {s}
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

/** Interview prep of one job: questions, grounded outlines, practice. */
export function InterviewDialog({ jobId, title, open, onClose, onOpenProfile, language }: Props) {
  const [prep, setPrep] = useState<interview.Prep | null | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [practice, setPractice] = useState(false);
  const [lang, setLang] = useState<Lang>(language === "tr" ? "tr" : "en");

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
  }, [open, jobId, language]);

  const generate = useCallback(
    (force: boolean) => {
      if (force && !window.confirm("Sorular yeniden üretilir; yazdığın pratik cevaplar ve geri bildirimler silinir. Devam edilsin mi?")) return;
      setBusy(true);
      setError("");
      InsightsService.GenerateInterview(jobId, force, lang)
        .then((p) => setPrep(p))
        .catch((e) => setError(errText(e)))
        .finally(() => setBusy(false));
    },
    [jobId, lang],
  );

  const remove = useCallback(() => {
    if (!window.confirm("Mülakat hazırlığı ve kayıtlı pratik cevapların silinsin mi?")) return;
    setBusy(true);
    setError("");
    InsightsService.DeleteInterview(jobId)
      .then(() => setPrep(null))
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  }, [jobId]);

  const questions = prep?.questions ?? [];
  const answered = questions.filter((q) => q.answer).length;
  const ask = prep?.ask ?? [];

  return (
    <Dialog open={open} title={`Mülakat hazırlığı: ${title}`} onClose={onClose} className="w-[820px]">
      <div className="max-h-[68vh] space-y-3 overflow-y-auto pr-1">
        {prep === undefined && !error && (
          <div className="flex items-center gap-2 py-6 text-[13px] text-subtle">
            <Loader2 size={14} className="animate-spin" />
            Yükleniyor…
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
                    Profile git
                  </button>
                </>
              )}
            </span>
          </div>
        )}
        {prep === null && (
          <div className="space-y-3 py-2">
            <p className="text-[13px] text-muted">
              Bu ilan için olası mülakat sorularını (teknik, davranışsal, şirket/rol), STAR biçiminde cevap taslaklarını ve mülakatta sorabileceğin soruları üretir. Taslaklar yalnızca profilindeki olgulara (ID'leriyle) dayanır; bir soruyu destekleyen olgu yoksa
              taslak yazılmaz, ne hazırlaman gerektiği söylenir. Sorular öneridir.
            </p>
            <p className="text-[12px] text-subtle">İlan metni ve şirket notların sorulara eklenir; seçtiğin dilde üretilir.</p>
            <div className="flex flex-wrap items-center gap-3">
              <Button variant="primary" disabled={busy} onClick={() => generate(false)}>
                {busy ? <Loader2 size={14} className="animate-spin" /> : <MessageSquareText size={14} />}
                Soruları üret
              </Button>
              <LangSelect value={lang} onChange={setLang} disabled={busy} />
              {busy && <span className="text-[12px] text-muted">Kaliteli modelle birkaç dakika sürebilir…</span>}
            </div>
          </div>
        )}
        {prep && (
          <>
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[12px] text-muted">
                {questions.length} soru, {answered} cevaplandı
              </span>
              {prep.stale && <Badge tone="warning">Profil değişti</Badge>}
              <span className="flex-1" />
              <Button size="sm" variant="outline" active={practice} onClick={() => setPractice((v) => !v)} title="Taslakları gizle, önce kendi cevabını yaz">
                Pratik modu
              </Button>
              <LangSelect value={lang} onChange={setLang} disabled={busy} />
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => generate(true)} title="Soruları yeniden üret (ilan ve şirket notların kullanılır; pratik cevapların silinir)">
                {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
                Yeniden üret
              </Button>
              <Button size="sm" variant="ghost" disabled={busy} onClick={remove} title="Mülakat hazırlığını ve pratik cevaplarını sil">
                <Trash2 size={12} />
                Sil
              </Button>
            </div>
            <p className="border-l-2 border-warning bg-warning/8 px-3 py-1.5 text-[12px] text-warning">{prep.disclaimer}</p>
            <ul className={cn("space-y-3", busy && "opacity-60")}>
              {questions.map((q) => (
                <QuestionCard key={q.id} jobId={jobId} q={q} facts={prep.facts ?? {}} practice={practice} onPrep={setPrep} />
              ))}
            </ul>
            <AskSection ask={ask} />
          </>
        )}
      </div>
    </Dialog>
  );
}
