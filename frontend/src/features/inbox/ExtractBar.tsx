import { useEffect, useRef, useState } from "react";
import { Link2, Mail, Plus } from "lucide-react";
import { PipelineService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";
import { useCommand } from "../../lib/commands";
import { AddUrlDialog } from "./AddUrlDialog";
import { EmailImportDialog } from "./EmailImportDialog";

interface Props {
  filter: model.JobFilter;
  selectedId: number | null;
  /** Called after jobs were queued or added, so the list refetches. */
  onQueued: () => void;
  onAdded: (jobId: number) => void;
}

/**
 * Extraction controls of the inbox: selected job, whole filtered list (with a
 * confirmation that shows how many jobs will be sent to the provider), and
 * the "Ekle" menu (URL, e-posta). The auto-extract toggle lives in Ayarlar.
 */
export function ExtractBar({ filter, selectedId, onQueued, onAdded }: Props) {
  const [confirm, setConfirm] = useState<number | null>(null);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const [addOpen, setAddOpen] = useState(false);
  const [emailOpen, setEmailOpen] = useState(false);

  const report = (text: string) => {
    setMsg(text);
    setTimeout(() => setMsg(""), 6000);
  };

  const extractSelected = () => {
    if (selectedId == null) return;
    setBusy(true);
    PipelineService.ExtractJobs([selectedId], false)
      .then((n) => {
        report(n > 0 ? "Sıraya eklendi" : "Zaten sırada");
        onQueued();
      })
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  const askFiltered = () => {
    setBusy(true);
    PipelineService.CountExtractable(filter, false)
      .then((n) => (n === 0 ? report("Listedeki tüm ilanlar zaten ayrıştırılmış ya da sırada") : setConfirm(n)))
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  // Palette commands share the button flows (including the cost confirmation).
  useCommand("extract-filtered", askFiltered);
  useCommand("add-url", () => setAddOpen(true));
  useCommand("email-import", () => setEmailOpen(true));

  const doFiltered = () => {
    setConfirm(null);
    setBusy(true);
    PipelineService.ExtractFiltered(filter, false)
      .then((n) => {
        report(`${n} ilan sıraya eklendi`);
        onQueued();
      })
      .catch((e) => report(errText(e)))
      .finally(() => setBusy(false));
  };

  // "Ekle" menu: URL and e-mail import share one button to keep the toolbar to one row.
  const [menu, setMenu] = useState(false);
  const menuRef = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!menu) return;
    const close = (e: MouseEvent) => {
      if (!menuRef.current?.contains(e.target as Node)) setMenu(false);
    };
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setMenu(false);
    window.addEventListener("mousedown", close);
    window.addEventListener("keydown", esc);
    return () => {
      window.removeEventListener("mousedown", close);
      window.removeEventListener("keydown", esc);
    };
  }, [menu]);
  const pick = (fn: () => void) => {
    setMenu(false);
    fn();
  };

  // Rendered as `contents` inside the inbox action row: buttons are row items,
  // confirmations and messages take a full line below them (order-2).
  return (
    <div className="contents">
      <Button size="sm" variant="outline" disabled={busy || selectedId == null} onClick={extractSelected} title="Seçili ilanı ayrıştır">
        Ayrıştır
      </Button>
      <Button size="sm" variant="outline" disabled={busy} onClick={askFiltered} title="Filtrelenmiş listedeki ilanları ayrıştır">
        Listeyi ayrıştır
      </Button>
      <span ref={menuRef} className="relative order-1 ml-auto">
        <Button size="sm" variant="ghost" active={menu} aria-haspopup="menu" aria-expanded={menu} onClick={() => setMenu((m) => !m)} title="İlanı elle ekle">
          <Plus size={12} />
          Ekle
        </Button>
        {menu && (
          <div role="menu" className="anim-pop absolute top-7 right-0 z-30 w-[220px] rounded-lg border border-grid bg-sheet py-1 shadow-pop">
            <button type="button" role="menuitem" className="flex h-8 w-full cursor-default items-center gap-2 px-3 text-left text-[13px] hover:bg-hover" onClick={() => pick(() => setAddOpen(true))}>
              <Link2 size={13} className="text-muted" />
              URL ile ekle
            </button>
            <button type="button" role="menuitem" className="flex h-8 w-full cursor-default items-center gap-2 px-3 text-left text-[13px] hover:bg-hover" onClick={() => pick(() => setEmailOpen(true))} title="İş alarmı e-postalarından (.eml/.mbox, yapıştır, IMAP) ilan ekle">
              <Mail size={13} className="text-muted" />
              E-posta ile ekle
            </button>
          </div>
        )}
      </span>
      {confirm !== null && (
        <div className="order-2 mt-1 flex basis-full flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1.5 text-[13px]">
          <span>{confirm.toLocaleString("tr-TR")} ilan seçili sağlayıcıya gönderilecek (kota/maliyet kullanır).</span>
          <Button size="sm" variant="primary" onClick={doFiltered}>
            Onayla
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setConfirm(null)}>
            Vazgeç
          </Button>
        </div>
      )}
      {msg && <div className="order-2 basis-full px-1.5 text-[12px] text-muted selectable">{msg}</div>}
      <AddUrlDialog open={addOpen} onClose={() => setAddOpen(false)} onAdded={onAdded} />
      <EmailImportDialog open={emailOpen} onClose={() => setEmailOpen(false)} onAdded={onQueued} />
    </div>
  );
}
