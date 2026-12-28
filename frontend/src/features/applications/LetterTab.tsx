import { useState, type MutableRefObject } from "react";
import { Loader2, RotateCcw } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Input } from "../../components/ui/input";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";
import { useDebouncedSave } from "../../lib/useDebouncedSave";
import { CopyButton } from "../../components/CopyButton";
import { ConfirmButton, Flags } from "./shared";

interface Props {
  jobId: number;
  view: apply.View;
  onView: (v: apply.View) => void;
  onRegenerate: (note: string) => void;
  busy: boolean;
  noProvider: boolean;
  /** Saves still waiting for their debounce, by slot; the parent runs them when the screen closes. */
  pending: MutableRefObject<Map<string, () => Promise<unknown>>>;
}

const wordCount = (s: string) => s.trim().split(/\s+/).filter(Boolean).length;

export function LetterTab({ jobId, view, onView, onRegenerate, busy, noProvider, pending }: Props) {
  const t = useT();
  const [text, setText] = useState(view.letter?.text ?? "");
  const [note, setNote] = useState(view.letter?.note ?? "");
  // Regeneration remounts this tab (key), so the initial state is enough; saves keep the draft.
  const letter = useDebouncedSave<apply.View, string>({
    value: text,
    snapshot: text,
    save: (t2) => ApplyService.SaveLetter(jobId, t2),
    delay: 800,
    slot: "letter",
    pending,
    onSaved: onView,
    deps: [jobId],
  });

  const noted = useDebouncedSave<apply.View, string>({
    value: note,
    snapshot: note,
    save: (n) => ApplyService.SaveNote(jobId, n),
    delay: 800,
    slot: "note",
    pending,
    onSaved: onView,
    deps: [jobId],
  });
  const saving = letter.saving || noted.saving;
  const error = letter.error || noted.error;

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
          <ConfirmButton needsConfirm={!!view.letter?.edited || text !== (view.letter?.text ?? "")} disabled={busy || noProvider} warn={t("applications.letter.editsLost")} onConfirm={() => onRegenerate(note)}>
            <RotateCcw size={12} />
            {text.trim() ? t("applications.letter.rewrite") : t("applications.letter.create")}
          </ConfirmButton>
        </div>
        {noProvider && <p className="text-[13px] text-muted">{t("applications.letter.noProvider")}</p>}
        <label className={cn("block", noProvider && "hidden")}>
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
