import { useState } from "react";
import { AlertCircle, CheckCircle2, ChevronDown, ChevronRight, RefreshCw, Settings2, Trash2 } from "lucide-react";
import { model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { formatDateTime, formatDuration, relativeTime } from "../../lib/format";
import { countryLabel, label, sourceLabels } from "../../lib/labels";
import { cn } from "../../lib/cn";

interface Props {
  row: model.SourceStatus;
  running: boolean;
  fetching: boolean; // this very source is being fetched right now
  onToggle: (enabled: boolean) => void;
  onFetch: () => void;
  onConfig: () => void;
  onRemove: () => void;
}

/** One source line of the Sources table; a failed fetch expands to its full error text. */
export function SourceRow({ row: r, running, fetching, onToggle, onFetch, onConfig, onRemove }: Props) {
  const [open, setOpen] = useState(false);
  const c = r.company;
  const off = c.disabled;
  const kw = (c.keywords ?? []).length;
  return (
    <>
      <tr className={cn("border-t border-grid hover:bg-hover/60", off && "opacity-55")}>
        <td className="w-8 pr-0 pl-6">
          <input
            type="checkbox"
            checked={!off}
            onChange={(e) => onToggle(e.target.checked)}
            title={off ? "Kapalı: \"Tümünü çek\" ve zamanlanmış çekimde atlanır" : "Açık"}
            aria-label={`${c.name} kaynağını aç/kapat`}
          />
        </td>
        <td className="max-w-[340px] px-2 py-1.5">
          <div className="flex items-center gap-1.5">
            <span className="font-semibold">{c.name}</span>
            {c.userAdded && <Badge tone="outline">Elle eklendi</Badge>}
            {(c.countries ?? []).length > 0 && (
              <Badge tone="outline" title="Yalnız bu ülkelerdeki ilanlar tutulur">
                {(c.countries ?? []).map(countryLabel).join(", ")}
              </Badge>
            )}
            {kw > 0 && (
              <Badge tone="outline" title={(c.keywords ?? []).join(", ")}>
                {kw} anahtar kelime
              </Badge>
            )}
          </div>
          {c.note && (
            <div className="truncate text-[12px] text-subtle" title={c.note}>
              {c.note}
            </div>
          )}
        </td>
        <td className="px-2 py-1.5 text-muted">{label(sourceLabels, c.ats)}</td>
        <td className="px-2 py-1.5 text-right tabular-nums">{r.jobCount}</td>
        <td className="px-2 py-1.5 text-right text-muted tabular-nums">{r.closedCount || ""}</td>
        <td className="px-2 py-1.5 text-muted" title={formatDateTime(r.lastFetchAt)}>
          {r.lastFetchAt ? relativeTime(r.lastFetchAt) : "Hiç"}
          {r.lastDurationMs > 0 && <span className="ml-2 text-subtle">{formatDuration(r.lastDurationMs)}</span>}
        </td>
        <td className="max-w-[240px] px-2 py-1.5">
          {r.lastError ? (
            <button
              type="button"
              onClick={() => setOpen(!open)}
              className="flex max-w-full items-center gap-1 rounded-sm text-risk cursor-default"
              title="Hata ayrıntısı için tıkla"
            >
              {open ? <ChevronDown size={13} className="shrink-0" /> : <ChevronRight size={13} className="shrink-0" />}
              <AlertCircle size={13} className="shrink-0" />
              <span className="truncate">{r.lastError}</span>
            </button>
          ) : r.lastSuccessAt ? (
            <span className="flex items-center gap-1 text-ok">
              <CheckCircle2 size={13} /> Çalışıyor
            </span>
          ) : (
            <span className="text-subtle">Bekliyor</span>
          )}
        </td>
        <td className="px-6 py-1.5 text-right whitespace-nowrap">
          <Button size="sm" variant="ghost" onClick={onConfig} title="Anahtar kelime filtresi ve arama ayarları">
            <Settings2 size={12} />
            Ayarlar
          </Button>{" "}
          {c.userAdded && (
            <>
              <Button size="sm" variant="danger" disabled={running} onClick={onRemove} title="Bu şirketi listeden kaldır">
                <Trash2 size={12} />
              </Button>{" "}
            </>
          )}
          <Button size="sm" variant="outline" disabled={running} onClick={onFetch}>
            <RefreshCw size={12} className={cn(fetching && "animate-spin")} />
            Şimdi çek
          </Button>
        </td>
      </tr>
      {open && r.lastError && (
        <tr className="bg-risk/5">
          <td />
          <td colSpan={7} className="px-2 pb-2 text-[12px]">
            <div className="selectable whitespace-pre-wrap text-risk">{r.lastError}</div>
            <dl className="mt-1 flex flex-wrap gap-x-6 text-[12px]">
              <div className="flex gap-1.5">
                <dt className="text-subtle">Son deneme</dt>
                <dd className="text-muted">{formatDateTime(r.lastFetchAt)}</dd>
              </div>
              <div className="flex gap-1.5">
                <dt className="text-subtle">Son başarılı çekim</dt>
                <dd className="text-muted">{r.lastSuccessAt ? formatDateTime(r.lastSuccessAt) : "Hiç yok"}</dd>
              </div>
            </dl>
            <p className="mt-1 text-[12px] text-muted">Önceki ilanlar korunur; bir sonraki çekimde yeniden denenir. Sürerse kaynağın Ayarlar'ından adresi kontrol et.</p>
          </td>
        </tr>
      )}
    </>
  );
}
