import { useCallback, useEffect, useState } from "react";
import { RefreshCw, AlertCircle, CheckCircle2 } from "lucide-react";
import { SourceService, model, type YouthallInfo } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Badge } from "../../components/ui/badge";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Separator } from "../../components/ui/separator";
import { formatDateTime, formatDuration, relativeTime } from "../../lib/format";
import { countryLabel, label, sourceLabels } from "../../lib/labels";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { cn } from "../../lib/cn";

interface Props {
  progress: model.FetchProgress;
}

export function SourcesPage({ progress }: Props) {
  const [rows, setRows] = useState<model.SourceStatus[]>([]);
  const [error, setError] = useState("");
  const [yt, setYt] = useState<YouthallInfo | null>(null);

  const load = useCallback(() => {
    SourceService.ListSources()
      .then((r) => {
        setRows(r ?? []);
        setError("");
      })
      .catch((e) => setError(String(e)));
  }, []);

  // Reload on mount and after every company finishes (progress.done moves).
  useEffect(load, [load, progress.done, progress.running]);

  useEffect(() => {
    SourceService.YouthallStatus()
      .then(setYt)
      .catch(() => {});
  }, [progress.done, progress.running]);

  const start = (fn: () => Promise<void>) => fn().catch((e) => setError(String(e)));

  const running = progress.running;
  const pct = progress.total ? Math.round((progress.done / progress.total) * 100) : 0;
  const totalJobs = rows.reduce((n, r) => n + r.jobCount, 0);
  const failing = rows.filter((r) => r.lastError).length;

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center gap-3 px-4", headerClass)} style={dragStyle}>
        <h1 className="text-[14px] font-semibold">Kaynaklar</h1>
        <span className="text-[12px] text-muted tabular-nums">
          {rows.length} şirket · {totalJobs.toLocaleString("tr-TR")} açık ilan
          {failing > 0 && <span className="text-danger"> · {failing} hatalı</span>}
        </span>
        <div className="ml-auto" style={noDragStyle}>
          <Button variant="primary" disabled={running} onClick={() => start(SourceService.FetchAll)}>
            <RefreshCw size={14} className={cn(running && "animate-spin")} />
            Tümünü çek
          </Button>
        </div>
      </div>

      {(running || progress.finishedAt) && (
        <div className="shrink-0 px-4 pb-3">
          <div className="h-1 overflow-hidden rounded bg-hover">
            <div className="h-full bg-accent transition-[width] duration-300" style={{ width: `${running ? pct : 100}%` }} />
          </div>
          <div className="mt-1.5 flex flex-wrap gap-x-3 text-[12px] text-muted tabular-nums">
            {running ? (
              <span>
                Çekiliyor: {progress.done}/{progress.total} şirket
              </span>
            ) : (
              <span>Son çekim tamamlandı {relativeTime(progress.finishedAt)}</span>
            )}
            <span>{progress.jobsSeen.toLocaleString("tr-TR")} ilan okundu</span>
            <span>{progress.newJobs.toLocaleString("tr-TR")} yeni</span>
            {progress.failed > 0 && <span className="text-danger">{progress.failed} hata</span>}
          </div>
        </div>
      )}
      {error && <div className="px-4 pb-2 text-[12px] text-danger">{error}</div>}
      {yt && (
        <div className="mx-4 mb-3 flex flex-wrap items-center gap-3 rounded-lg border border-border bg-panel/60 px-3.5 py-2.5 text-[12.5px]">
          <div>
            <div className="font-medium">Youthall</div>
            <div className="text-[11.5px] text-subtle">Staj ve yetenek programları · sitemap + sayfa verisi (JSON-LD) · en az 2 sn arayla, artımlı</div>
          </div>
          <span className="text-muted tabular-nums">
            {yt.open.toLocaleString("tr-TR")} açık / {yt.jobs.toLocaleString("tr-TR")} ilan
          </span>
          <span className="text-muted" title={formatDateTime(yt.lastRunAt)}>
            {yt.lastRunAt ? `Son çalışma ${relativeTime(yt.lastRunAt)} · ${yt.lastFetched} sayfa, ${yt.lastNew} yeni` : "Hiç çalışmadı"}
          </span>
          {yt.lastError && (
            <span className="flex max-w-[320px] items-center gap-1 text-danger" title={yt.lastError}>
              <AlertCircle size={13} className="shrink-0" />
              <span className="truncate">{yt.lastError}</span>
            </span>
          )}
          <div className="ml-auto">
            <Button
              size="sm"
              variant="outline"
              disabled={running}
              onClick={() => start(SourceService.FetchYouthall)}
              title="Yeni ve değişen sayfaları çek (bir seferde en fazla 60 sayfa)"
            >
              <RefreshCw size={12} className={cn(running && progress.current === "youthall" && "animate-spin")} />
              Youthall'ı çek
            </Button>
          </div>
        </div>
      )}
      <Separator />

      <ScrollArea className="flex-1">
        <table className="w-full border-collapse text-[12.5px]">
          <thead className="sticky top-0 z-10 bg-bg">
            <tr className="text-left text-[11px] tracking-wide text-subtle uppercase">
              <th className="px-4 py-2 font-semibold">Şirket</th>
              <th className="px-2 py-2 font-semibold">ATS</th>
              <th className="px-2 py-2 text-right font-semibold">Açık</th>
              <th className="px-2 py-2 text-right font-semibold">Kapanan</th>
              <th className="px-2 py-2 font-semibold">Son çekim</th>
              <th className="px-2 py-2 font-semibold">Durum</th>
              <th className="px-4 py-2" />
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => {
              const isCurrent = running && progress.current === r.company.slug;
              return (
                <tr key={r.company.slug} className="border-t border-border/70 hover:bg-hover/60">
                  <td className="max-w-[340px] px-4 py-1.5">
                    <div className="flex items-center gap-1.5">
                      <span className="font-medium">{r.company.name}</span>
                      {(r.company.countries ?? []).length > 0 && (
                        <Badge tone="outline" title="Yalnız bu ülkelerdeki ilanlar tutulur">
                          {(r.company.countries ?? []).map(countryLabel).join(", ")}
                        </Badge>
                      )}
                    </div>
                    {r.company.note && <div className="truncate text-[11.5px] text-subtle" title={r.company.note}>{r.company.note}</div>}
                  </td>
                  <td className="px-2 py-1.5 text-muted">{label(sourceLabels, r.company.ats)}</td>
                  <td className="px-2 py-1.5 text-right tabular-nums">{r.jobCount}</td>
                  <td className="px-2 py-1.5 text-right text-muted tabular-nums">{r.closedCount || ""}</td>
                  <td className="px-2 py-1.5 text-muted" title={formatDateTime(r.lastFetchAt)}>
                    {r.lastFetchAt ? relativeTime(r.lastFetchAt) : "Hiç"}
                    {r.lastDurationMs > 0 && <span className="text-subtle"> · {formatDuration(r.lastDurationMs)}</span>}
                  </td>
                  <td className="max-w-[260px] px-2 py-1.5">
                    {r.lastError ? (
                      <span className="flex items-center gap-1 text-danger" title={r.lastError}>
                        <AlertCircle size={13} className="shrink-0" />
                        <span className="truncate">{r.lastError}</span>
                      </span>
                    ) : r.lastSuccessAt ? (
                      <span className="flex items-center gap-1 text-success">
                        <CheckCircle2 size={13} /> Çalışıyor
                      </span>
                    ) : (
                      <span className="text-subtle">Bekliyor</span>
                    )}
                  </td>
                  <td className="px-4 py-1.5 text-right">
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={running}
                      onClick={() => start(() => SourceService.FetchCompany(r.company.slug))}
                    >
                      <RefreshCw size={12} className={cn(isCurrent && "animate-spin")} />
                      Şimdi çek
                    </Button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </ScrollArea>
    </div>
  );
}
