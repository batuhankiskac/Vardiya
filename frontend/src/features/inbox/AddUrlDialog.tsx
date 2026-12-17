import { useState } from "react";
import { Loader2 } from "lucide-react";
import { PipelineService, type AddResult } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { errText } from "../../lib/errors";

interface Props {
  open: boolean;
  onClose: () => void;
  onAdded: (jobId: number) => void;
}

/** "URL ile ekle": paste any job URL; the page is fetched and extracted. */
export function AddUrlDialog({ open, onClose, onAdded }: Props) {
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<AddResult | null>(null);

  const close = () => {
    setUrl("");
    setError("");
    setResult(null);
    onClose();
  };

  const submit = () => {
    if (!url.trim() || busy) return;
    setBusy(true);
    setError("");
    PipelineService.AddByURL(url.trim())
      .then((r) => {
        setResult(r);
        onAdded(r.jobId);
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <Dialog open={open} title="URL ile ekle" onClose={close}>
      {result ? (
        <div className="space-y-3 text-[13px]">
          <div>
            <div className="font-semibold">{result.title}</div>
            <div className="text-muted">{result.company}</div>
          </div>
          <ul className="list-disc space-y-0.5 pl-4 text-[12px] text-muted">
            <li>{result.created ? "Havuza eklendi" : "Bu adres zaten havuzdaydı; güncellendi"}</li>
            <li>{result.fromJsonLd ? "Sayfadaki yapılandırılmış ilan verisi (JSON-LD) kullanıldı" : "Sayfa metni okundu"}</li>
            <li>{result.queued ? "Ayrıştırma sıraya eklendi" : "Ayrıştırma sıraya eklenmedi"}</li>
          </ul>
          {result.warning && <div className="text-[12px] text-warning">{result.warning}</div>}
          <div className="flex justify-end">
            <Button variant="primary" onClick={close}>
              Tamam
            </Button>
          </div>
        </div>
      ) : (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">
            Bir ilan sayfasının adresini yapıştır. Sayfa indirilir (robots.txt'e uyulur), ilan verisi okunur ve seçili sağlayıcıyla
            ayrıştırılır. Kaynak "Elle eklendi" olarak görünür.
          </p>
          <Input
            autoFocus
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && submit()}
            placeholder="https://…"
            spellCheck={false}
          />
          {error && <div className="text-[12px] text-danger">{error}</div>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              Vazgeç
            </Button>
            <Button variant="primary" disabled={busy || !url.trim()} onClick={submit}>
              {busy && <Loader2 size={13} className="animate-spin" />}
              Ekle
            </Button>
          </div>
        </div>
      )}
    </Dialog>
  );
}
