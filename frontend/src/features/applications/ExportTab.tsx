import { useState } from "react";
import { Check, Copy, FileText, Languages, Loader2, UserRound } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { TextArea } from "../profile/fields";
import { copyText } from "../../lib/clipboard";
import { errText } from "../../lib/errors";
import { Flags } from "./shared";

interface Props {
  jobId: number;
  view: apply.View;
}

function CopyButton({ text, label = "Kopyala" }: { text: string; label?: string }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      size="sm"
      variant="outline"
      disabled={!text}
      onClick={() => {
        copyText(text);
        setDone(true);
        setTimeout(() => setDone(false), 1400);
      }}
    >
      {done ? <Check size={12} /> : <Copy size={12} />}
      {done ? "Kopyalandı" : label}
    </Button>
  );
}

/** Export extras: plain-text CV, LinkedIn suggestion, CV in the other language. */
export function ExportTab({ jobId, view }: Props) {
  const [plain, setPlain] = useState("");
  const [li, setLi] = useState<apply.LinkedInResult | null>(null);
  const [variant, setVariant] = useState<apply.LangVariant | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const other = view.lang === "tr" ? "en" : "tr";
  const otherName = other === "tr" ? "Türkçe" : "English";

  const run = <T,>(key: string, p: Promise<T>, set: (v: T) => void) => {
    setBusy(key);
    setError("");
    p.then(set)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(""));
  };

  return (
    <ScrollArea className="min-w-0 flex-1">
      <div className="mx-auto max-w-[820px] space-y-6 px-6 py-5">
        {error && <div className="selectable rounded-md bg-danger/10 px-3 py-1.5 text-[12px] text-danger">{error}</div>}

        <section className="space-y-2">
          <div className="flex items-center gap-2">
            <FileText size={14} className="text-muted" />
            <h2 className="text-[13px] font-semibold">Düz metin CV</h2>
            <span className="flex-1" />
            <Button size="sm" variant="outline" disabled={busy === "plain"} onClick={() => run("plain", ApplyService.PlainTextCV(jobId), setPlain)}>
              {busy === "plain" && <Loader2 size={12} className="animate-spin" />}
              {plain ? "Yenile" : "Oluştur"}
            </Button>
            <CopyButton text={plain} />
          </div>
          <p className="text-[12px] text-muted">Yalnızca metin kabul eden formlara yapıştırmak için. Paketin dilinde ve şu anki maddelerinle üretilir; klasöre de cv-metin.txt olarak yazılır.</p>
          {plain && <TextArea rows={14} readOnly value={plain} spellCheck={false} className="font-mono text-[12px]" />}
        </section>

        <section className="space-y-2">
          <div className="flex items-center gap-2">
            <UserRound size={14} className="text-muted" />
            <h2 className="text-[13px] font-semibold">LinkedIn başlık ve Hakkında önerisi</h2>
            <span className="flex-1" />
            <Button size="sm" variant="outline" disabled={busy === "li"} onClick={() => run("li", ApplyService.LinkedIn(jobId), setLi)}>
              {busy === "li" && <Loader2 size={12} className="animate-spin" />}
              {li ? "Yeniden yaz" : "Öner"}
            </Button>
          </div>
          <p className="text-[12px] text-muted">CV'deki olgulardan yazılır ve doğrulayıcıdan geçer; kopyalamadan önce oku, kendi sesine uydur.</p>
          {li && (
            <div className="space-y-2 rounded-md border border-border bg-panel/50 p-3">
              <div className="flex items-center gap-2 text-[11.5px] text-subtle">
                Başlık ({[...li.headline].length} karakter)
                <span className="flex-1" />
                <CopyButton text={li.headline} />
              </div>
              <p className="selectable text-[13px] font-medium">{li.headline}</p>
              <div className="flex items-center gap-2 text-[11.5px] text-subtle">
                Hakkında ({li.about.split(/\s+/).filter(Boolean).length} kelime)
                <span className="flex-1" />
                <CopyButton text={li.about} />
              </div>
              <p className="selectable text-[13px] leading-relaxed whitespace-pre-wrap">{li.about}</p>
              <Flags flags={li.flags} />
              <p className="text-[11px] text-subtle">Dayandığı olgular: {(li.factIds ?? []).join(", ") || "yok"}</p>
            </div>
          )}
        </section>

        <section className="space-y-2">
          <div className="flex items-center gap-2">
            <Languages size={14} className="text-muted" />
            <h2 className="text-[13px] font-semibold">{otherName} CV sürümü</h2>
            <span className="flex-1" />
            <Button size="sm" variant="outline" disabled={busy === "lang"} onClick={() => run("lang", ApplyService.CVInLanguage(jobId, other), setVariant)}>
              {busy === "lang" && <Loader2 size={12} className="animate-spin" />}
              {variant ? "Yeniden oluştur" : `${otherName} CV oluştur`}
            </Button>
          </div>
          <p className="text-[12px] text-muted">Aynı olgular seçili şablonla diğer dilde yeniden yazılır ve başvuru klasörüne ayrı PDF olarak kaydedilir. Bu paketteki CV değişmez.</p>
          {variant && (
            <div className="space-y-2 rounded-md border border-border bg-panel/50 p-3 text-[12.5px]">
              <p className="selectable">
                Kaydedildi: <code>{variant.path}</code> ({variant.pages} sayfa)
              </p>
              {variant.missingLabels > 0 && <p className="text-warning">{variant.missingLabels} profil etiketinin bu dilde karşılığı yok; Profil &gt; Etiketleri çevir ile ekle.</p>}
              {(variant.flagErrors > 0 || variant.flagWarns > 0) && (
                <p className={variant.flagErrors > 0 ? "text-danger" : "text-warning"}>
                  Doğrulayıcı: {variant.flagErrors} hata, {variant.flagWarns} uyarı. Kontrol et:
                </p>
              )}
              <ul className="space-y-1.5">
                {(variant.bullets ?? []).map((b) => (
                  <li key={b.factId}>
                    <span className="selectable">{b.text}</span>
                    <Flags flags={b.flags} />
                  </li>
                ))}
              </ul>
              <div className="flex justify-end">
                <CopyButton text={variant.text} label="Düz metni kopyala" />
              </div>
            </div>
          )}
        </section>
      </div>
    </ScrollArea>
  );
}
