import { useEffect, useState } from "react";
import { SourceService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { label, queryLabels, sourceLabels } from "../../lib/labels";

interface Props {
  source: model.SourceStatus | null;
  onClose: () => void;
  onSaved: () => void;
}

const areaClass =
  "w-full rounded-md border border-border bg-elevated px-2 py-1.5 text-[12.5px] text-fg select-text outline-none focus:border-accent focus:ring-2 focus:ring-accent/20";

const toLines = (s: string) => s.split(/[\n,]/).map((l) => l.trim()).filter(Boolean);

/** Per-source keyword filter and sub-queries. */
export function SourceConfigDialog({ source, onClose, onSaved }: Props) {
  const [keywords, setKeywords] = useState("");
  const [queries, setQueries] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!source) return;
    setKeywords((source.company.keywords ?? []).join("\n"));
    setQueries((source.company.queries ?? []).join("\n"));
    setError("");
  }, [source]);

  if (!source) return null;
  const q = queryLabels[source.company.ats];

  const save = () => {
    setSaving(true);
    SourceService.SetSourceConfig(source.company.slug, toLines(keywords), q ? toLines(queries) : (source.company.queries ?? []))
      .then(() => {
        onSaved();
        onClose();
      })
      .catch((e) => setError(String(e)))
      .finally(() => setSaving(false));
  };

  return (
    <Dialog open title={`${source.company.name} · ayarlar`} onClose={onClose} className="w-[560px]">
      <div className="space-y-3 text-[12.5px]">
        <p className="text-muted">
          {label(sourceLabels, source.company.ats)} kaynağından gelen ilanlardan yalnızca başlığı, kategorisi ya da etiketleri bu anahtar
          kelimelerden en az biriyle eşleşenler havuza alınır. Boş bırakırsan hepsi alınır. Değişiklik bir sonraki çekimde geçerli olur.
        </p>
        <div>
          <div className="mb-1 font-medium">Anahtar kelime filtresi</div>
          <textarea className={areaClass} rows={6} value={keywords} onChange={(e) => setKeywords(e.target.value)} placeholder="Her satıra ya da virgülle bir kelime: intern, junior, yazılım ..." />
          <div className="mt-1 text-[11.5px] text-subtle">Kelime başı eşleşir ("intern" → "internship"); 3 harfe kadar olanlar tam kelime olmalıdır ("ai" → "air" değil).</div>
        </div>
        {q && (
          <div>
            <div className="mb-1 font-medium">{q.title}</div>
            <textarea className={areaClass} rows={4} value={queries} onChange={(e) => setQueries(e.target.value)} />
            <div className="mt-1 text-[11.5px] text-subtle">{q.hint} Boş bırakırsan varsayılanlar kullanılır.</div>
          </div>
        )}
        {error && <div className="text-danger">{error}</div>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Vazgeç
          </Button>
          <Button variant="primary" disabled={saving} onClick={save}>
            Kaydet
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
