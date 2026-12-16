import { useCallback, useEffect, useState } from "react";
import { AlertCircle, Loader2, MessageSquareText, RefreshCw, Sparkles } from "lucide-react";
import { InsightsService, interview } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { TextArea } from "../profile/fields";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";

const kindLabels: Record<string, string> = { technical: "Teknik", behavioral: "Davranışsal", company: "Şirket / rol" };

function Outline({ q, facts }: { q: interview.Question; facts: Record<string, string | undefined> }) {
  if (!q.grounded || !q.star) {
    return (
      <div className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-[12.5px]">
        <div className="font-medium text-warning">Profilinde bu soruyu destekleyen bir olgu yok</div>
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
    <div className="rounded-md border border-border bg-panel/60 px-3 py-2">
      <div className="mb-1 text-[11px] font-semibold tracking-wide text-subtle uppercase">Cevap taslağı (STAR)</div>
      <dl className="grid grid-cols-[3.5rem_1fr] gap-x-3 gap-y-1 text-[12.5px]">
        {rows
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-muted">{k}</dt>
              <dd className="selectable">{v}</dd>
            </div>
          ))}
      </dl>
      <div className="mt-2 flex flex-wrap items-center gap-1.5 border-t border-border pt-2 text-[11.5px] text-muted">
        <span>Dayandığı olgular:</span>
        {(q.factIds ?? []).map((id) => (
          <Badge key={id} tone="accent" title={facts[id] ?? ""}>
            {id}
          </Badge>
        ))}
      </div>
      <ul className="mt-1 space-y-0.5 text-[11.5px] text-subtle">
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
    <li className="space-y-2 rounded-lg border border-border px-3.5 py-3">
      <div className="flex flex-wrap items-center gap-1.5">
        <Badge tone={q.kind === "technical" ? "accent" : q.kind === "behavioral" ? "success" : "neutral"}>{kindLabels[q.kind] ?? q.kind}</Badge>
        {q.skill && <Badge tone="outline">{q.skill}</Badge>}
        {q.answer && <Badge tone="outline">Cevaplandı</Badge>}
      </div>
      <p className="selectable text-[13.5px] leading-snug font-medium">{q.text}</p>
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
          {dirty && <span className="text-[11.5px] text-subtle">Kaydedilmemiş değişiklik var</span>}
        </div>
      </div>
      {error && (
        <div className="flex items-start gap-1.5 text-[12px] text-danger">
          <AlertCircle size={13} className="mt-0.5 shrink-0" />
          <span className="selectable">{error}</span>
        </div>
      )}
      {fb && (
        <div className="selectable space-y-1 rounded-md bg-accent-soft/50 px-3 py-2 text-[12.5px]">
          <p className="font-medium">{fb.summary}</p>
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
}

/** Interview prep of one job: questions, grounded outlines, practice. */
export function InterviewDialog({ jobId, title, open, onClose, onOpenProfile }: Props) {
  const [prep, setPrep] = useState<interview.Prep | null | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [practice, setPractice] = useState(false);

  useEffect(() => {
    if (!open) return;
    setPrep(undefined);
    setError("");
    InsightsService.Interview(jobId)
      .then(setPrep)
      .catch((e) => {
        setPrep(null);
        setError(errText(e));
      });
  }, [open, jobId]);

  const generate = useCallback(
    (force: boolean) => {
      if (force && !window.confirm("Sorular yeniden üretilir; yazdığın pratik cevaplar ve geri bildirimler silinir. Devam edilsin mi?")) return;
      setBusy(true);
      setError("");
      InsightsService.GenerateInterview(jobId, force)
        .then((p) => setPrep(p))
        .catch((e) => setError(errText(e)))
        .finally(() => setBusy(false));
    },
    [jobId],
  );

  const questions = prep?.questions ?? [];
  const answered = questions.filter((q) => q.answer).length;

  return (
    <Dialog open={open} title={`Mülakat hazırlığı · ${title}`} onClose={onClose} className="w-[820px]">
      <div className="max-h-[68vh] space-y-3 overflow-y-auto pr-1">
        {prep === undefined && !error && (
          <div className="flex items-center gap-2 py-6 text-[13px] text-subtle">
            <Loader2 size={14} className="animate-spin" />
            Yükleniyor…
          </div>
        )}
        {error && (
          <div className="flex items-start gap-1.5 text-[12.5px] text-danger">
            <AlertCircle size={13} className="mt-0.5 shrink-0" />
            <span className="selectable">
              {error}
              {onOpenProfile && /profil/i.test(error) && (
                <>
                  {" "}
                  <button type="button" className="text-accent underline cursor-default" onClick={() => { onClose(); onOpenProfile(); }}>
                    Profile git
                  </button>
                </>
              )}
            </span>
          </div>
        )}
        {prep === null && (
          <div className="space-y-3 py-2">
            <p className="text-[12.5px] text-muted">
              Bu ilan için olası mülakat sorularını (teknik, davranışsal, şirket/rol) ve STAR biçiminde cevap taslaklarını üretir. Taslaklar yalnızca profilindeki olgulara (ID'leriyle) dayanır; bir soruyu destekleyen olgu yoksa
              taslak yazılmaz, ne hazırlaman gerektiği söylenir. Sorular öneridir.
            </p>
            <Button variant="primary" disabled={busy} onClick={() => generate(false)}>
              {busy ? <Loader2 size={14} className="animate-spin" /> : <MessageSquareText size={14} />}
              Soruları üret
            </Button>
            {busy && <span className="ml-2 text-[12px] text-muted">Kaliteli modelle birkaç dakika sürebilir…</span>}
          </div>
        )}
        {prep && (
          <>
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[12px] text-muted">
                {questions.length} soru · {answered} cevaplandı
              </span>
              {prep.stale && <Badge tone="warning">Profil değişti</Badge>}
              <span className="flex-1" />
              <Button size="sm" variant="outline" active={practice} onClick={() => setPractice((v) => !v)} title="Taslakları gizle, önce kendi cevabını yaz">
                Pratik modu
              </Button>
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => generate(true)} title="Soruları yeniden üret (pratik cevapların silinir)">
                {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
                Yeniden üret
              </Button>
            </div>
            <p className="rounded-md bg-warning/10 px-3 py-1.5 text-[11.5px] text-warning">{prep.disclaimer}</p>
            <ul className={cn("space-y-3", busy && "opacity-60")}>
              {questions.map((q) => (
                <QuestionCard key={q.id} jobId={jobId} q={q} facts={prep.facts ?? {}} practice={practice} onPrep={setPrep} />
              ))}
            </ul>
          </>
        )}
      </div>
    </Dialog>
  );
}
