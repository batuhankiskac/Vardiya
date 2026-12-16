import { useCallback, useEffect, useState } from "react";
import { RefreshCw, AlertCircle, Plus } from "lucide-react";
import { SourceService, model, type YouthallInfo } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Separator } from "../../components/ui/separator";
import { Select } from "../../components/ui/select";
import { formatDateTime, relativeTime } from "../../lib/format";
import { AddCompanyDialog } from "./AddCompanyDialog";
import { SourceConfigDialog } from "./SourceConfigDialog";
import { SourceRow } from "./SourceRow";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { cn } from "../../lib/cn";

interface Props {
  progress: model.FetchProgress;
}

export function SourcesPage({ progress }: Props) {
  const [rows, setRows] = useState<model.SourceStatus[]>([]);
  const [error, setError] = useState("");
  const [yt, setYt] = useState<YouthallInfo | null>(null);
  const [hours, setHours] = useState(0);
  const [adding, setAdding] = useState(false);
  const [configFor, setConfigFor] = useState<model.SourceStatus | null>(null);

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

  useEffect(() => {
    SourceService.AutoRefreshHours()
      .then(setHours)
      .catch(() => {});
  }, []);

  const changeHours = (v: string) => {
    const n = Number(v);
    setHours(n);
    SourceService.SetAutoRefreshHours(n).catch((e) => setError(String(e)));
  };

  const toggle = (slug: string, enabled: boolean) =>
    SourceService.SetSourceEnabled(slug, enabled)
      .then(load)
      .catch((e) => setError(String(e)));

  const remove = (r: model.SourceStatus) => {
    if (!window.confirm(`"${r.company.name}" listeden kaldırılsın mı? Daha önce çekilen ilanlar kalır ama yenilenmez.`)) return;
    SourceService.RemoveCompany(r.company.slug)
      .then(load)
      .catch((e) => setError(String(e)));
  };

  const start = (fn: () => Promise<void>) => fn().catch((e) => setError(String(e)));

  const running = progress.running;
  const pct = progress.total ? Math.round((progress.done / progress.total) * 100) : 0;
  const totalJobs = rows.reduce((n, r) => n + r.jobCount, 0);
  const failing = rows.filter((r) => r.lastError).length;
  const groups: { kind: string; title: string; hint: string; rows: model.SourceStatus[] }[] = [
    { kind: "platform", title: "Türkiye platformları", hint: "Kariyer.net (JSON arama ağ geçidi) ve Youthall", rows: [] },
    { kind: "aggregator", title: "Toplayıcılar", hint: "Uzaktan çalışma ve Avrupa ilan akışları; ilanlar kaynağa bağlantı ve \"via\" etiketiyle gösterilir", rows: [] },
    { kind: "ats", title: "ATS şirketleri", hint: "Tek tek şirket kariyer panoları", rows: [] },
  ];
  for (const r of rows) (groups.find((g) => g.kind === r.kind) ?? groups[2]).rows.push(r);

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center gap-3 px-4", headerClass)} style={dragStyle}>
        <h1 className="text-[14px] font-semibold">Kaynaklar</h1>
        <span className="text-[12px] text-muted tabular-nums">
          {rows.length} kaynak · {totalJobs.toLocaleString("tr-TR")} açık ilan
          {failing > 0 && <span className="text-danger"> · {failing} hatalı</span>}
        </span>
        <div className="ml-auto flex items-center gap-2" style={noDragStyle}>
          <label className="flex items-center gap-1.5 text-[12px] text-muted" title="Uygulama açıkken seçilen aralıkla tüm açık kaynaklar çekilir">
            Otomatik yenile
            <Select
              className="w-[110px]"
              value={String(hours)}
              onValueChange={changeHours}
              options={[
                { value: "0", label: "Kapalı" },
                { value: "1", label: "Her 1 saat" },
                { value: "3", label: "Her 3 saat" },
                { value: "6", label: "Her 6 saat" },
                { value: "12", label: "Her 12 saat" },
                { value: "24", label: "Günde 1" },
              ]}
            />
          </label>
          <Button variant="outline" onClick={() => setAdding(true)}>
            <Plus size={14} />
            Şirket ekle
          </Button>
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
        {groups
          .filter((g) => g.rows.length > 0)
          .map((g) => (
            <section key={g.kind} className="pb-3">
              <div className="sticky top-0 z-10 flex items-baseline gap-2 bg-bg px-4 pt-3 pb-1.5">
                <h2 className="text-[12.5px] font-semibold">{g.title}</h2>
                <span className="text-[11.5px] text-subtle">
                  {g.rows.length} kaynak · {g.rows.reduce((n, r) => n + r.jobCount, 0).toLocaleString("tr-TR")} açık ilan · {g.hint}
                </span>
              </div>
              <table className="w-full border-collapse text-[12.5px]">
                <thead>
                  <tr className="text-left text-[11px] tracking-wide text-subtle uppercase">
                    <th className="w-8 pl-4" />
                    <th className="px-2 py-1.5 font-semibold">Kaynak</th>
                    <th className="px-2 py-1.5 font-semibold">Tür</th>
                    <th className="px-2 py-1.5 text-right font-semibold">Açık</th>
                    <th className="px-2 py-1.5 text-right font-semibold">Kapanan</th>
                    <th className="px-2 py-1.5 font-semibold">Son çekim</th>
                    <th className="px-2 py-1.5 font-semibold">Durum</th>
                    <th className="px-4 py-1.5" />
                  </tr>
                </thead>
                <tbody>
                  {g.rows.map((r) => (
                    <SourceRow
                      key={r.company.slug}
                      row={r}
                      running={running}
                      fetching={running && progress.current === r.company.slug}
                      onToggle={(on) => toggle(r.company.slug, on)}
                      onFetch={() => start(() => SourceService.FetchCompany(r.company.slug))}
                      onConfig={() => setConfigFor(r)}
                      onRemove={() => remove(r)}
                    />
                  ))}
                </tbody>
              </table>
            </section>
          ))}
      </ScrollArea>
      <AddCompanyDialog
        open={adding}
        onClose={() => setAdding(false)}
        onAdded={(slug) => {
          load();
          start(() => SourceService.FetchCompany(slug));
        }}
      />
      <SourceConfigDialog source={configFor} onClose={() => setConfigFor(null)} onSaved={load} />
    </div>
  );
}
