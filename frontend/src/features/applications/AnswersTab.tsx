import { useEffect, useRef, useState, type MutableRefObject } from "react";
import { Loader2, RotateCcw } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Badge, type BadgeTone } from "../../components/ui/badge";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
import { useT, type MessageKey } from "../../i18n";
import { useDebouncedSave } from "../../lib/useDebouncedSave";
import { CopyButton } from "../../components/CopyButton";
import { ConfirmButton, Flags } from "./shared";

interface Props {
  jobId: number;
  view: apply.View;
  onView: (v: apply.View) => void;
  onRegenerate: () => void;
  busy: boolean;
  /** Without one the bank and the profile fill the answers and written text stays. */
  noProvider: boolean;
  /** See LetterTab. */
  pending: MutableRefObject<Map<string, () => Promise<unknown>>>;
}

const sourceLabel: Record<string, [MessageKey, BadgeTone]> = {
  bank: ["applications.answers.srcBank", "success"],
  profile: ["applications.answers.srcProfile", "accent"],
  generated: ["applications.answers.srcGenerated", "outline"],
  user: ["applications.answers.srcUser", "accent"],
  empty: ["applications.answers.srcEmpty", "neutral"],
};

export function AnswersTab({ jobId, view, onView, onRegenerate, busy, noProvider, pending }: Props) {
  const t = useT();
  const [texts, setTexts] = useState<Record<string, string>>(() => Object.fromEntries((view.answers ?? []).map((a) => [a.key, a.text])));
  // The keys whose text is the user's; "sent" ones may be stored although no view has
  // come back yet. The others follow the view: rewriting the CV takes over the notice
  // period and pay the profile states now.
  const mine = useRef(new Map<string, "typed" | "sent">());
  const edit = (key: string, text: string, stored: string) => {
    if (text === stored && mine.current.get(key) !== "sent") mine.current.delete(key);
    else if (!mine.current.has(key)) mine.current.set(key, "typed");
    setTexts((cur) => ({ ...cur, [key]: text }));
  };
  useEffect(() => {
    setTexts((cur) => {
      const next = { ...cur };
      for (const a of view.answers ?? []) {
        if (cur[a.key] === a.text) mine.current.delete(a.key);
        else if (!mine.current.has(a.key)) next[a.key] = a.text;
      }
      return JSON.stringify(next) === JSON.stringify(cur) ? cur : next;
    });
  }, [view.answers]);
  const { saving, error, dirty } = useDebouncedSave<apply.View, Record<string, string>>({
    value: texts,
    snapshot: JSON.stringify(texts),
    save: (ts) => {
      const own = Object.entries(ts).filter(([key]) => mine.current.has(key));
      for (const [key] of own) mine.current.set(key, "sent");
      return ApplyService.SaveAnswers(jobId, own.map(([key, text]) => ({ key, text })));
    },
    delay: 800,
    slot: "answers",
    pending,
    onSaved: onView,
    deps: [jobId],
  });

  const anyUser = (view.answers ?? []).some((a) => a.source === "user") || dirty;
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
          <ConfirmButton needsConfirm={anyUser && !noProvider} disabled={busy} warn={t("applications.shared.editsLost")} onConfirm={onRegenerate}>
            <RotateCcw size={12} />
            {t("applications.answers.regen")}
          </ConfirmButton>
        </div>
        <p className="text-[12px] text-muted">{t("applications.answers.hint")}</p>
        {error && <p className="selectable text-[13px] text-risk">{error}</p>}
        {(view.answers ?? []).map((a) => {
          const text = texts[a.key] ?? "";
          const [lblKey, tone] = sourceLabel[a.text.trim() ? a.source : "empty"] ?? [null, "neutral" as BadgeTone];
          const lbl = lblKey ? t(lblKey) : a.source;
          const changed = text !== a.text;
          return (
            <section key={a.key} className="border-t border-grid pt-3">
              <div className="mb-1.5 flex items-center gap-2">
                <h3 className="text-[13px] font-semibold">{a.question}</h3>
                <Badge tone={changed ? "accent" : tone}>{changed ? t("applications.answers.srcUser") : lbl}</Badge>
                <span className="flex-1" />
                <CopyButton text={text} name={a.question} />
              </div>
              <TextArea rows={3} aria-label={a.question} value={text} placeholder={t("applications.answers.placeholder")} onChange={(e) => edit(a.key, e.target.value, a.text)} />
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
