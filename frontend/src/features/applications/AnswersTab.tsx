import { useEffect, useRef, useState, type MutableRefObject } from "react";
import { Loader2, RotateCcw } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Badge, type BadgeTone } from "../../components/ui/badge";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
import { useT, type MessageKey } from "../../i18n";
import { errText } from "../../lib/errors";
import { CopyButton } from "../../components/CopyButton";
import { ConfirmButton, Flags } from "./shared";

interface Props {
  jobId: number;
  view: apply.View;
  onView: (v: apply.View) => void;
  onRegenerate: () => void;
  busy: boolean;
  /** See LetterTab. */
  pending: MutableRefObject<(() => Promise<unknown>) | null>;
}

const sourceLabel: Record<string, [MessageKey, BadgeTone]> = {
  bank: ["applications.answers.srcBank", "success"],
  profile: ["applications.answers.srcProfile", "accent"],
  generated: ["applications.answers.srcGenerated", "outline"],
  user: ["applications.answers.srcUser", "accent"],
  empty: ["applications.answers.srcEmpty", "neutral"],
};

export function AnswersTab({ jobId, view, onView, onRegenerate, busy, pending }: Props) {
  const t = useT();
  const [texts, setTexts] = useState<Record<string, string>>(() => Object.fromEntries((view.answers ?? []).map((a) => [a.key, a.text])));
  const baseline = useRef(JSON.stringify(texts));
  const sent = useRef(baseline.current); // see LetterTab
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const seq = useRef(0);

  useEffect(() => {
    const json = JSON.stringify(texts);
    pending.current = null;
    if (json === baseline.current && json === sent.current) return;
    const edits = Object.entries(texts).map(([key, text]) => ({ key, text }));
    const flush = () => ApplyService.SaveAnswers(jobId, edits);
    pending.current = flush;
    const timer = setTimeout(() => {
      const my = ++seq.current;
      sent.current = json;
      setSaving(true);
      ApplyService.SaveAnswers(jobId, edits)
        .then((v) => {
          if (my !== seq.current || !v) return;
          baseline.current = json;
          if (pending.current === flush) pending.current = null;
          setError("");
          onView(v);
        })
        .catch((e) => my === seq.current && setError(errText(e)))
        .finally(() => my === seq.current && setSaving(false));
    }, 800);
    return () => clearTimeout(timer);
  }, [texts, jobId, onView, pending]);

  const anyUser = (view.answers ?? []).some((a) => a.source === "user") || JSON.stringify(texts) !== baseline.current;
  const flagsByKey = new Map((view.answerViews ?? []).map((a) => [a.key, a.flags]));
  const allText = (view.answers ?? []).map((a) => `${a.question}\n${texts[a.key] ?? a.text}`).join("\n\n");

  return (
    <ScrollArea className="flex-1">
      <div className="max-w-[760px] space-y-4 px-6 py-4">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="text-[18px] font-bold">{t("applications.answers.title")}</h2>
          {saving && <Loader2 size={12} className="animate-spin text-subtle" />}
          <span className="flex-1" />
          <CopyButton text={allText} label={t("applications.answers.copyAll")} />
          <ConfirmButton needsConfirm={anyUser} disabled={busy} warn={t("applications.shared.editsLost")} onConfirm={onRegenerate}>
            <RotateCcw size={12} />
            {t("applications.answers.regen")}
          </ConfirmButton>
        </div>
        <p className="text-[12px] text-muted">{t("applications.answers.hint")}</p>
        {error && <p className="selectable text-[13px] text-risk">{error}</p>}
        {(view.answers ?? []).map((a) => {
          const text = texts[a.key] ?? "";
          const [lblKey, tone] = sourceLabel[a.source] ?? [null, "neutral" as BadgeTone];
          const lbl = lblKey ? t(lblKey) : a.source;
          const changed = text !== a.text;
          return (
            <section key={a.key} className="border-t border-grid pt-3">
              <div className="mb-1.5 flex items-center gap-2">
                <h3 className="text-[13px] font-semibold">{a.question}</h3>
                <Badge tone={changed ? "accent" : tone}>{changed ? t("applications.answers.srcUser") : lbl}</Badge>
                <span className="flex-1" />
                <CopyButton text={text} />
              </div>
              <TextArea rows={3} value={text} placeholder={t("applications.answers.placeholder")} onChange={(e) => setTexts((cur) => ({ ...cur, [a.key]: e.target.value }))} />
              {a.note && !text.trim() && <p className="mt-1 text-[12px] text-subtle">{a.note}</p>}
              {a.note && text.trim() && a.source === "bank" && <p className="mt-1 text-[12px] text-subtle">{a.note}</p>}
              {(a.factIds ?? []).length > 0 && (
                <p className="mt-1 flex flex-wrap items-center gap-1 text-[12px] text-subtle">
                  {t("applications.shared.basedOn")}
                  {(a.factIds ?? []).map((id) => (
                    <code key={id} className="rounded-xs bg-hover px-1 text-muted">
                      {id}
                    </code>
                  ))}
                </p>
              )}
              <Flags flags={flagsByKey.get(a.key)} />
            </section>
          );
        })}
      </div>
    </ScrollArea>
  );
}
