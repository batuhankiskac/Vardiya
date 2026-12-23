import { useEffect, useRef, useState, type MutableRefObject } from "react";
import { Loader2, RotateCcw } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Input } from "../../components/ui/input";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
import { useT } from "../../i18n";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { CopyButton } from "../../components/CopyButton";
import { ConfirmButton, Flags } from "./shared";

interface Props {
  jobId: number;
  view: apply.View;
  onView: (v: apply.View) => void;
  onRegenerate: (note: string) => void;
  busy: boolean;
  /** Holds the save of an edit that is still waiting for the debounce; the parent runs it when the screen closes. */
  pending: MutableRefObject<(() => Promise<unknown>) | null>;
}

const wordCount = (s: string) => s.trim().split(/\s+/).filter(Boolean).length;

export function LetterTab({ jobId, view, onView, onRegenerate, busy, pending }: Props) {
  const t = useT();
  const [text, setText] = useState(view.letter?.text ?? "");
  const [note, setNote] = useState(view.letter?.note ?? "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const baseline = useRef(view.letter?.text ?? "");
  const sent = useRef(baseline.current); // the newest text given to the server, maybe not stored yet
  const seq = useRef(0);

  // Regeneration remounts this tab (key), so the initial state is enough; saves keep the draft.
  useEffect(() => {
    pending.current = null;
    if (text === baseline.current && text === sent.current) return;
    const flush = () => ApplyService.SaveLetter(jobId, text);
    pending.current = flush;
    const timer = setTimeout(() => {
      const my = ++seq.current;
      sent.current = text;
      setSaving(true);
      ApplyService.SaveLetter(jobId, text)
        .then((v) => {
          if (my !== seq.current || !v) return;
          baseline.current = text;
          if (pending.current === flush) pending.current = null;
          setError("");
          onView(v);
        })
        .catch((e) => my === seq.current && setError(errText(e)))
        .finally(() => my === seq.current && setSaving(false));
    }, 800);
    return () => clearTimeout(timer);
  }, [text, jobId, onView, pending]);

  const words = wordCount(text);
  return (
    <ScrollArea className="flex-1">
      <div className="max-w-[760px] space-y-3 px-6 py-4">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="text-[18px] font-bold">{t("applications.letter.title")}</h2>
          {view.letter?.edited && <Badge tone="neutral">{t("applications.shared.edited")}</Badge>}
          {saving && <Loader2 size={12} className="animate-spin text-subtle" />}
          <span className="flex-1" />
          <CopyButton text={text} />
          <ConfirmButton needsConfirm={!!view.letter?.edited || text !== (view.letter?.text ?? "")} disabled={busy} warn={t("applications.letter.editsLost")} onConfirm={() => onRegenerate(note)}>
            <RotateCcw size={12} />
            {text.trim() ? t("applications.letter.rewrite") : t("applications.letter.create")}
          </ConfirmButton>
        </div>
        <label className="block">
          <span className="text-[12px] text-muted">{t("applications.letter.noteLabel")}</span>
          <Input className="mt-1" value={note} placeholder={t("applications.letter.notePlaceholder")} onChange={(e) => setNote(e.target.value)} />
        </label>
        {error && <p className="selectable text-[13px] text-risk">{error}</p>}
        <TextArea rows={16} value={text} placeholder={t("applications.letter.placeholder")} onChange={(e) => setText(e.target.value)} className="leading-relaxed" />
        <div className="flex items-center gap-3 text-[12px]">
          <span className={cn(words > 250 ? "text-danger" : words > 200 ? "text-warning" : "text-muted")}>{t("applications.letter.words", { count: words })}</span>
          <span className="text-subtle">{t("applications.letter.limit", { count: 250 })}</span>
          {(view.letter?.factIds ?? []).length > 0 && (
            <span className="flex flex-wrap items-center gap-1 text-subtle">
              {t("applications.shared.basedOn")}
              {(view.letter.factIds ?? []).map((id) => (
                <code key={id} className="rounded-xs bg-hover px-1 text-[12px] text-muted">
                  {id}
                </code>
              ))}
            </span>
          )}
        </div>
        <Flags flags={view.letterFlags} />
        {(view.letterFlags ?? []).length === 0 && text.trim() && <p className="text-[12px] text-success">{t("applications.letter.validatorOk")}</p>}
      </div>
    </ScrollArea>
  );
}
