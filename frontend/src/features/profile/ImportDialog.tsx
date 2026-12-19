import { useMemo, useState } from "react";
import { Loader2, Sparkles } from "lucide-react";
import { ProfileService, type SaveResult, profile } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { errText } from "../../lib/errors";
import { TextArea } from "./fields";

const sectionLabels: Record<string, string> = {
  basics: "Temel bilgiler",
  education: "Eğitim",
  experience: "Deneyim",
  projects: "Projeler",
  skills: "Beceriler",
  languages: "Diller",
  certifications: "Sertifikalar",
  licences: "Ehliyet ve lisanslar",
  bullet: "Var olan kayda yeni maddeler",
};
const sectionOrder = ["basics", "education", "experience", "bullet", "projects", "skills", "languages", "certifications", "licences"];

interface Props {
  open: boolean;
  onClose: () => void;
  onApplied: (res: SaveResult) => void;
}

/**
 * "CV metninden içe aktar": paste text, the quality model proposes facts with
 * verbatim source quotes (unverified ones are dropped in Go), the user
 * reviews them and accepts per item. Nothing is saved before "Uygula".
 */
export function ImportDialog({ open, onClose, onApplied }: Props) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [prop, setProp] = useState<profile.ImportProposal | null>(null);

  const analyse = () => {
    setBusy(true);
    setError("");
    ProfileService.ImportCV(text)
      .then(setProp)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <Dialog open={open} onClose={onClose} title="CV metninden içe aktar" className="w-[780px]">
      {!prop ? (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">
            CV'nin metnini yapıştır. Model yalnızca CV'de yazanı yapılandırır (yeni bilgi eklemez); her kayıt CV'den birebir alıntıyla gelir ve alıntısı CV'de bulunmayanlar elenir. Hiçbir şey sen onaylamadan kaydedilmez. Kaliteli görev sağlayıcısını kullanır.
          </p>
          <TextArea rows={14} value={text} onChange={(e) => setText(e.target.value)} placeholder="CV metni…" spellCheck={false} />
          {error && <div className="text-[13px] text-risk selectable">{error}</div>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={onClose}>
              Vazgeç
            </Button>
            <Button variant="primary" disabled={busy || text.trim().length < MIN_CV_CHARS} onClick={analyse}>
              {busy ? <Loader2 size={13} className="animate-spin" /> : <Sparkles size={13} />}
              Analiz et
            </Button>
          </div>
        </div>
      ) : (
        <ImportReview
          proposal={prop}
          onBack={() => setProp(null)}
          onApplied={(res) => {
            onApplied(res);
            setProp(null);
            setText("");
            onClose();
          }}
        />
      )}
    </Dialog>
  );
}

/** Minimum CV text length the Go importer accepts (profile.ProposeFromCV). */
export const MIN_CV_CHARS = 80;

interface ReviewProps {
  proposal: profile.ImportProposal;
  onBack: () => void;
  onApplied: (res: SaveResult) => void;
  backLabel?: string;
  applyLabel?: (n: number) => string;
  /** Max height of the scrolling list; the onboarding page has more room than the dialog. */
  listClassName?: string;
}

/**
 * Review of a CV import proposal: grouped changes, "zaten var" ones
 * unticked, and one button that applies the ticked ones and saves the
 * profile. Shared by ImportDialog and the onboarding "CV'n" step.
 */
export function ImportReview({ proposal, onBack, onApplied, backLabel = "Geri", applyLabel, listClassName }: ReviewProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const changes = proposal.changes ?? [];
  const [picked, setPicked] = useState<Set<string>>(() => new Set(changes.filter((c) => !c.duplicate).map((c) => c.key)));

  const grouped = useMemo(() => {
    const by = new Map<string, profile.ImportChange[]>();
    for (const c of changes) by.set(c.section, [...(by.get(c.section) ?? []), c]);
    // Known sections in order, then any section the UI has no label for yet (never hide a proposal).
    const order = [...sectionOrder.filter((s) => by.has(s)), ...[...by.keys()].filter((s) => !sectionOrder.includes(s))];
    return order.map((s) => [s, by.get(s)!] as const);
  }, [changes]);

  const apply = () => {
    setBusy(true);
    setError("");
    ProfileService.ApplyImport(changes.filter((c) => picked.has(c.key)))
      .then((res) => {
        if (!res.ok) {
          setError(res.error || "Profil geçersiz");
          return;
        }
        onApplied(res);
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <div className="space-y-3">
      <div className="text-[12px] text-muted">
        {changes.length} öneri.{proposal.dropped > 0 && ` ${proposal.dropped} kayıt CV'de doğrulanamadığı için elendi.`} Uygulanacakları seç; "zaten var" olanlar işaretsiz gelir.
      </div>
      <div className={listClassName ?? "scroll-thin max-h-[52vh] space-y-4 overflow-auto pr-1"}>
        {grouped.map(([section, list]) => (
          <section key={section}>
            <h3 className="mb-1 text-[13px] font-bold">{sectionLabels[section] ?? section}</h3>
            <div className="space-y-1.5">
              {list.map((c) => (
                <label key={c.key} className="flex cursor-default items-start gap-2 rounded-sm border border-grid bg-paper px-2.5 py-2">
                  <input
                    type="checkbox"
                    className="mt-0.5"
                    checked={picked.has(c.key)}
                    onChange={(e) => {
                      const n = new Set(picked);
                      if (e.target.checked) n.add(c.key);
                      else n.delete(c.key);
                      setPicked(n);
                    }}
                  />
                  <span className="min-w-0 flex-1 text-[13px]">
                    <span className="flex flex-wrap items-center gap-1.5">
                      <span className="font-semibold">{c.title}</span>
                      {c.op === "update" && <Badge tone="warning">değişiyor</Badge>}
                      {c.op === "fill" && <Badge tone="success">yeni</Badge>}
                      {c.duplicate && <Badge tone="outline">zaten var</Badge>}
                    </span>
                    {c.old && <span className="block text-danger line-through">{c.old}</span>}
                    {(c.lines ?? []).map((l, i) => (
                      <span key={i} className="selectable block text-muted">
                        {l}
                      </span>
                    ))}
                    {c.quote && c.section !== "basics" && c.section !== "bullet" && (
                      <span className="selectable mt-0.5 block text-[12px] text-subtle">
                        CV'de: <q>{c.quote}</q>
                      </span>
                    )}
                  </span>
                </label>
              ))}
            </div>
          </section>
        ))}
        {changes.length === 0 && <p className="text-[13px] text-subtle">Eklenecek yeni bir şey bulunamadı.</p>}
      </div>
      {error && <div className="text-[13px] text-risk selectable">{error}</div>}
      <div className="flex justify-between">
        <Button variant="ghost" onClick={onBack}>
          {backLabel}
        </Button>
        <Button variant="primary" disabled={busy || picked.size === 0} onClick={apply}>
          {busy && <Loader2 size={13} className="animate-spin" />}
          {applyLabel ? applyLabel(picked.size) : `Seçilenleri uygula (${picked.size})`}
        </Button>
      </div>
    </div>
  );
}
