import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { errText } from "../../lib/errors";
import { formatDate } from "../../lib/format";
import { label, remoteLabels, roleLabels, sourceLabels, typeLabels } from "../../lib/labels";
import { BarList, Sparkline, Stat } from "./charts";

export function MarketTab({ active, onOpenJob }: { active: boolean; onOpenJob: (id: number, title: string) => void }) {
  const [rep, setRep] = useState<insights.MarketReport | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!active) return;
    InsightsService.Market()
      .then((r) => {
        setRep(r);
        setError("");
      })
      .catch((e) => setError(errText(e)));
  }, [active]);

  if (error) return <p className="selectable py-4 text-[12px] text-danger">{error}</p>;
  if (!rep)
    return (
      <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
        <Loader2 size={14} className="animate-spin" />
        Yükleniyor…
      </div>
    );
  const weekly = rep.weekly ?? [];
  return (
    <div className="space-y-3">
      <div className="grid grid-cols-3 gap-3">
        <Stat label="Açık ilan" value={rep.open} />
        <Stat label="Bu hafta yeni" value={rep.newThisWeek} hint="son 7 gün" />
        <Stat label="Yakında kapanıyor" value={rep.closingSoon} hint="14 gün içinde son başvuru" />
      </div>
      <section className="rounded-lg border border-border bg-panel/60 px-3.5 py-3">
        <h3 className="mb-2 text-[11px] font-semibold tracking-wide text-subtle uppercase">Haftalık yeni ilan (12 hafta)</h3>
        <Sparkline values={weekly} width={420} height={48} title="Haftalık yeni ilan sayısı" />
        <div className="mt-1 flex justify-between text-[10.5px] text-subtle">
          <span>{rep.weeks?.[0] ? formatDate(rep.weeks[0]) : ""}</span>
          <span>bu hafta: {weekly[weekly.length - 1] ?? 0}</span>
        </div>
      </section>
      <div className="grid grid-cols-2 gap-3">
        <BarList title="Kaynağa göre" rows={rep.bySource ?? []} labelOf={(v) => label(sourceLabels, v)} />
        <BarList title="Role göre" rows={rep.byRole ?? []} labelOf={(v) => (v ? label(roleLabels, v) : "Sınıflandırılmadı")} />
        <BarList title="Çalışma türüne göre" rows={rep.byType ?? []} labelOf={(v) => label(typeLabels, v)} />
        <BarList title="Çalışma şekline göre" rows={rep.byRemote ?? []} labelOf={(v) => label(remoteLabels, v)} />
        <BarList title="Şehre göre (ilk 10)" rows={rep.byCity ?? []} labelOf={(v) => v || "Belirtilmemiş"} className="col-span-2" />
      </div>
      {(rep.closing ?? []).length > 0 && (
        <section className="rounded-lg border border-border bg-panel/60 px-3.5 py-3">
          <h3 className="mb-2 text-[11px] font-semibold tracking-wide text-subtle uppercase">Yakında kapanıyor</h3>
          <ul className="divide-y divide-border text-[12.5px]">
            {(rep.closing ?? []).map((c) => (
              <li key={c.id}>
                <button
                  type="button"
                  onClick={() => onOpenJob(c.id, c.title)}
                  title="Gelen kutusunda aç"
                  className="flex w-full cursor-default items-center gap-2 rounded px-1 py-1.5 text-left hover:bg-hover"
                >
                  <span className="min-w-0 flex-1 truncate">
                    <span className="font-medium">{c.company}</span> <span className="text-muted">· {c.title}</span>
                  </span>
                  <span className="shrink-0 text-[11.5px] text-subtle">{c.daysLeft === 0 ? "bugün" : `${c.daysLeft} gün`}</span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
