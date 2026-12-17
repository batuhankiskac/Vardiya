import { useEffect, useState } from "react";
import { Link2, Mail, Sparkles } from "lucide-react";
import { PipelineService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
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
 * confirmation that shows how many jobs will be sent to the provider), the
 * auto-extract toggle for new jobs, and "URL ile ekle".
 */
export function ExtractBar({ filter, selectedId, onQueued, onAdded }: Props) {
  const [auto, setAuto] = useState(false);
  const [confirm, setConfirm] = useState<number | null>(null);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const [addOpen, setAddOpen] = useState(false);
  const [emailOpen, setEmailOpen] = useState(false);

  useEffect(() => {
    PipelineService.AutoExtract().then(setAuto).catch(() => {});
  }, []);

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

  const toggleAuto = (on: boolean) => {
    setAuto(on);
    PipelineService.SetAutoExtract(on).catch((e) => {
      setAuto(!on);
      report(errText(e));
    });
  };

  return (
    <div className="shrink-0 border-b border-grid bg-paper px-3 py-1.5">
      <div className="flex flex-wrap items-center gap-1.5">
        <Button size="sm" variant="outline" disabled={busy || selectedId == null} onClick={extractSelected} title="Seçili ilanı ayrıştır">
          <Sparkles size={12} />
          Ayrıştır
        </Button>
        <Button size="sm" variant="outline" disabled={busy} onClick={askFiltered} title="Filtrelenmiş listedeki ilanları ayrıştır">
          <Sparkles size={12} />
          Listeyi ayrıştır
        </Button>
        <Button size="sm" variant="ghost" onClick={() => setAddOpen(true)} title="Bir ilan adresini yapıştırarak ekle">
          <Link2 size={12} />
          URL ile ekle
        </Button>
        <Button size="sm" variant="ghost" onClick={() => setEmailOpen(true)} title="İş alarmı e-postalarından (.eml/.mbox, yapıştır, IMAP) ilan ekle">
          <Mail size={12} />
          E-posta ile ekle
        </Button>
      </div>
      {confirm !== null && (
        <div className="mt-1.5 flex flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1.5 text-[13px]">
          <span>
            {confirm.toLocaleString("tr-TR")} ilan seçili sağlayıcıya gönderilecek (kota/maliyet kullanır).
          </span>
          <Button size="sm" variant="primary" onClick={doFiltered}>
            Onayla
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setConfirm(null)}>
            Vazgeç
          </Button>
        </div>
      )}
      <div className="mt-0.5 flex items-center justify-between gap-2">
        <Checkbox checked={auto} onChange={toggleAuto} label="Yeni ilanları otomatik ayrıştır" />
      </div>
      {msg && <div className="px-1.5 pb-0.5 text-[12px] text-muted selectable">{msg}</div>}
      <AddUrlDialog open={addOpen} onClose={() => setAddOpen(false)} onAdded={onAdded} />
      <EmailImportDialog open={emailOpen} onClose={() => setEmailOpen(false)} onAdded={onQueued} />
    </div>
  );
}
