import { useEffect, useMemo, useState } from "react";
import { Loader2, Wand2 } from "lucide-react";
import { ProfileService, type SaveResult, profile } from "../../lib/api";
import type { StrengthenProposal } from "../../../bindings/github.com/batuhankiskac/vardiya/services";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { errText } from "../../lib/errors";
import { Flags } from "../applications/shared";
import { TextArea } from "./fields";

interface Props {
  open: boolean;
  onClose: () => void;
  onApplied: (res: SaveResult) => void;
}

type Step = "pick" | "ask" | "review";

/**
 * "Maddeleri güçlendir": short bullets get targeted questions; the improved
 * bullet is written ONLY from the typed answers (and the old text), checked by
 * the fabrication validator, and added as a NEW fact with the answers kept as
 * its evidence. The old bullet stays.
 */
export function StrengthenDialog({ open, onClose, onApplied }: Props) {
  const [step, setStep] = useState<Step>("pick");
  const [weak, setWeak] = useState<profile.WeakBullet[]>([]);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [questions, setQuestions] = useState<profile.BulletQuestions[]>([]);
  const [answers, setAnswers] = useState<Record<string, string[]>>({});
  const [proposals, setProposals] = useState<StrengthenProposal[]>([]);
  const [texts, setTexts] = useState<Record<string, string>>({});
  const [accepted, setAccepted] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setStep("pick");
    setError("");
    ProfileService.WeakBullets()
      .then((w) => {
        setWeak(w ?? []);
        setPicked(new Set());
      })
      .catch((e) => setError(errText(e)));
  }, [open]);

  const byId = useMemo(() => new Map(weak.map((w) => [w.id, w])), [weak]);

  const ask = () => {
    setBusy(true);
    setError("");
    ProfileService.StrengthenQuestions([...picked])
      .then((q) => {
        const list = q ?? [];
        setQuestions(list);
        setAnswers(Object.fromEntries(list.map((b) => [b.id, (b.questions ?? []).map(() => "")])));
        setStep("ask");
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const propose = () => {
    setBusy(true);
    setError("");
    const payload = questions.map((b) => ({
      id: b.id,
      answers: (b.questions ?? []).map((q, i) => ({ question: q, answer: answers[b.id]?.[i] ?? "" })),
    })) as profile.BulletAnswers[];
    ProfileService.StrengthenPropose(payload)
      .then((r) => {
        const list = r ?? [];
        setProposals(list);
        setTexts(Object.fromEntries(list.map((p) => [p.bulletId, p.text])));
        setAccepted(new Set(list.filter((p) => !(p.flags ?? []).some((f) => f.severity === "error")).map((p) => p.bulletId)));
        setStep("review");
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const save = () => {
    setBusy(true);
    setError("");
    const list = proposals.filter((p) => accepted.has(p.bulletId)).map((p) => ({ ...p, text: texts[p.bulletId] ?? p.text })) as profile.Strengthened[];
    ProfileService.StrengthenApply(list)
      .then((res) => {
        if (!res.ok) {
          setError(res.error || "Profil geçersiz");
          return;
        }
        onApplied(res);
        onClose();
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  const answered = Object.values(answers).some((a) => a.some((s) => s.trim() !== ""));

  return (
    <Dialog open={open} onClose={onClose} title="Maddeleri güçlendir" className="w-[780px]">
      {step === "pick" && (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">
            Kısa ya da sayısız maddeler için sana sorular sorulur. Yeni madde yalnızca senin yazdığın cevaplardan oluşturulur (uydurma yok); cevapların profilde kanıt olarak saklanır ve yeni madde yeni bir olgu kimliği alır. Eski madde profilde kalır.
          </p>
          <div className="scroll-thin max-h-[48vh] space-y-1.5 overflow-auto pr-1">
            {weak.length === 0 && <p className="text-[12.5px] text-subtle">Güçlendirilecek kısa madde bulunamadı.</p>}
            {weak.map((w) => (
              <label key={w.id} className="flex cursor-default items-start gap-2 rounded-md border border-border/70 bg-panel/50 px-2.5 py-2">
                <input
                  type="checkbox"
                  className="mt-0.5"
                  checked={picked.has(w.id)}
                  onChange={(e) => {
                    const n = new Set(picked);
                    if (e.target.checked) n.add(w.id);
                    else n.delete(w.id);
                    setPicked(n);
                  }}
                />
                <span className="min-w-0 flex-1 text-[12.5px]">
                  <span className="flex items-center gap-1.5">
                    <span className="text-[11px] tracking-wide text-subtle uppercase">{w.item}</span>
                    <Badge tone="outline">{w.why}</Badge>
                  </span>
                  <span className="selectable block">{w.text}</span>
                </span>
              </label>
            ))}
          </div>
          {error && <div className="selectable text-[12px] text-danger">{error}</div>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={onClose}>
              Vazgeç
            </Button>
            <Button variant="primary" disabled={busy || picked.size === 0} onClick={ask}>
              {busy ? <Loader2 size={13} className="animate-spin" /> : <Wand2 size={13} />}
              Sorulara geç ({picked.size})
            </Button>
          </div>
        </div>
      )}

      {step === "ask" && (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">Bildiğin kadarını kısaca yaz; boş bıraktığın soru kullanılmaz. Bilmediğin sayıyı tahmin etme.</p>
          <div className="scroll-thin max-h-[54vh] space-y-4 overflow-auto pr-1">
            {questions.map((b) => (
              <section key={b.id} className="rounded-md border border-border/70 bg-panel/50 p-2.5">
                <div className="mb-1.5 text-[11px] tracking-wide text-subtle uppercase">{byId.get(b.id)?.item}</div>
                <p className="selectable mb-2 text-[12.5px] font-medium">{byId.get(b.id)?.text}</p>
                <div className="space-y-2">
                  {(b.questions ?? []).map((q, i) => (
                    <label key={i} className="block">
                      <span className="selectable text-[12px] text-muted">{q}</span>
                      <TextArea
                        rows={1}
                        value={answers[b.id]?.[i] ?? ""}
                        onChange={(e) => setAnswers({ ...answers, [b.id]: (answers[b.id] ?? []).map((v, k) => (k === i ? e.target.value : v)) })}
                      />
                    </label>
                  ))}
                </div>
              </section>
            ))}
          </div>
          {error && <div className="selectable text-[12px] text-danger">{error}</div>}
          <div className="flex justify-between">
            <Button variant="ghost" onClick={() => setStep("pick")}>
              Geri
            </Button>
            <Button variant="primary" disabled={busy || !answered} onClick={propose}>
              {busy ? <Loader2 size={13} className="animate-spin" /> : <Wand2 size={13} />}
              Maddeleri yaz
            </Button>
          </div>
        </div>
      )}

      {step === "review" && (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">Önerileri düzenleyip onayla. Kırmızı uyarılı olanlar cevaplarında olmayan bir bilgi içeriyor; düzeltmeden eklenmez (işaretsiz gelir).</p>
          <div className="scroll-thin max-h-[54vh] space-y-3 overflow-auto pr-1">
            {proposals.length === 0 && <p className="text-[12.5px] text-subtle">Cevap yazılmadığı için öneri çıkmadı.</p>}
            {proposals.map((p) => (
              <div key={p.bulletId} className="rounded-md border border-border/70 bg-panel/50 p-2.5">
                <label className="mb-1.5 flex items-center gap-2 text-[11px] tracking-wide text-subtle uppercase">
                  <input
                    type="checkbox"
                    checked={accepted.has(p.bulletId)}
                    onChange={(e) => {
                      const n = new Set(accepted);
                      if (e.target.checked) n.add(p.bulletId);
                      else n.delete(p.bulletId);
                      setAccepted(n);
                    }}
                  />
                  {p.item}
                </label>
                <p className="selectable mb-1 text-[12px] text-danger line-through">{p.old}</p>
                <TextArea rows={2} value={texts[p.bulletId] ?? ""} onChange={(e) => setTexts({ ...texts, [p.bulletId]: e.target.value })} />
                <Flags flags={p.flags} />
                <p className="selectable mt-1 text-[11px] text-subtle">Kanıt (cevapların): {p.evidence}</p>
              </div>
            ))}
          </div>
          {error && <div className="selectable text-[12px] text-danger">{error}</div>}
          <div className="flex justify-between">
            <Button variant="ghost" onClick={() => setStep("ask")}>
              Geri
            </Button>
            <Button variant="primary" disabled={busy || accepted.size === 0} onClick={save}>
              {busy && <Loader2 size={13} className="animate-spin" />}
              Yeni madde olarak ekle ({accepted.size})
            </Button>
          </div>
        </div>
      )}
    </Dialog>
  );
}
