import { useEffect, useRef, useState } from "react";
import { Loader2, RotateCcw } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Input } from "../../components/ui/input";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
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
}

const wordCount = (s: string) => s.trim().split(/\s+/).filter(Boolean).length;

export function LetterTab({ jobId, view, onView, onRegenerate, busy }: Props) {
  const [text, setText] = useState(view.letter?.text ?? "");
  const [note, setNote] = useState(view.letter?.note ?? "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const baseline = useRef(view.letter?.text ?? "");
  const seq = useRef(0);

  // Regeneration remounts this tab (key), so the initial state is enough; saves keep the draft.
  useEffect(() => {
    if (text === baseline.current) return;
    const t = setTimeout(() => {
      const my = ++seq.current;
      setSaving(true);
      ApplyService.SaveLetter(jobId, text)
        .then((v) => {
          if (my !== seq.current || !v) return;
          baseline.current = text;
          setError("");
          onView(v);
        })
        .catch((e) => my === seq.current && setError(errText(e)))
        .finally(() => my === seq.current && setSaving(false));
    }, 800);
    return () => clearTimeout(t);
  }, [text, jobId, onView]);

  const words = wordCount(text);
  return (
    <ScrollArea className="flex-1">
      <div className="max-w-[760px] space-y-3 px-6 py-4">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="text-[18px] font-bold">Ön yazı</h2>
          {view.letter?.edited && <Badge tone="neutral">Düzenlendi</Badge>}
          {saving && <Loader2 size={12} className="animate-spin text-subtle" />}
          <span className="flex-1" />
          <CopyButton text={text} />
          <ConfirmButton needsConfirm={!!view.letter?.edited || text !== (view.letter?.text ?? "")} disabled={busy} warn="Yazdığın metin silinir." onConfirm={() => onRegenerate(note)}>
            <RotateCcw size={12} />
            {text.trim() ? "Yeniden yaz" : "Ön yazı oluştur"}
          </ConfirmButton>
        </div>
        <label className="block">
          <span className="text-[12px] text-muted">Motivasyon notun (isteğe bağlı, kendi cümlen: ön yazıda yalnızca bundan ve ilandaki somut ayrıntılardan yararlanılır)</span>
          <Input className="mt-1" value={note} placeholder="Örn. Robotik yazılım alanında staj yapmak istiyorum çünkü ..." onChange={(e) => setNote(e.target.value)} />
        </label>
        {error && <p className="selectable text-[13px] text-risk">{error}</p>}
        <TextArea rows={16} value={text} placeholder="Ön yazı henüz yok." onChange={(e) => setText(e.target.value)} className="leading-relaxed" />
        <div className="flex items-center gap-3 text-[12px]">
          <span className={cn(words > 250 ? "text-danger" : words > 200 ? "text-warning" : "text-muted")}>{words} kelime</span>
          <span className="text-subtle">sınır 250</span>
          {(view.letter?.factIds ?? []).length > 0 && (
            <span className="flex flex-wrap items-center gap-1 text-subtle">
              Dayandığı olgular:
              {(view.letter.factIds ?? []).map((id) => (
                <code key={id} className="rounded-xs bg-hover px-1 text-[12px] text-muted">
                  {id}
                </code>
              ))}
            </span>
          )}
        </div>
        <Flags flags={view.letterFlags} />
        {(view.letterFlags ?? []).length === 0 && text.trim() && <p className="text-[12px] text-success">Doğrulayıcı: desteksiz sayı, teknoloji veya jenerik ifade bulunmadı.</p>}
      </div>
    </ScrollArea>
  );
}
