import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { errText } from "../../lib/errors";
import { formatDate } from "../../lib/format";
import { label, remoteLabels, roleLabels, sourceLabels, typeLabels } from "../../lib/labels";
import { EmptyState } from "../../components/EmptyState";
import { BarList, Sparkline, Stat } from "./charts";

export function MarketTab({ active, onOpenJob, onOpenInbox }: { active: boolean; onOpenJob: (id: number, title: string) => void; onOpenInbox?: () => void }) {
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

  if (error) return <p className="selectable py-4 text-[13px] text-risk">Pazar verisi yüklenemedi: {error}</p>;
  if (!rep)
    return (
      <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
        <Loader2 size={14} className="animate-spin" />
        Yükleniyor…
      </div>
    );
  if (rep.open === 0)
    return (
      <div className="flex min-h-[320px]">
        <EmptyState
          title="Piyasa özeti için açık ilan yok"
          hint="İlanları çektikten sonra kaynak, rol, şehir ve haftalık yeni ilan dağılımı burada görünür."
          action={onOpenInbox ? { label: "Gelen Kutusu'na git", onClick: onOpenInbox } : undefined}
        />
      </div>
    );
  const weekly = rep.weekly ?? [];
  return (
    <div className="space-y-5">
      <div className="grid grid-cols-3 gap-6">
        <Stat label="Açık ilan" value={rep.open} />
        <Stat label="Bu hafta yeni" value={rep.newThisWeek} hint="son 7 gün" />
        <Stat label="Yakında kapanıyor" value={rep.closingSoon} hint="14 gün içinde son başvuru" />
      </div>
      <section className="border-t border-grid pt-4">
        <h3 className="mb-2 text-[15px] font-bold">Haftalık yeni ilan (12 hafta)</h3>
        <Sparkline values={weekly} width={420} height={48} title="Haftalık yeni ilan sayısı" />
        <div className="mt-1 flex justify-between text-[12px] text-subtle">
          <span>{rep.weeks?.[0] ? formatDate(rep.weeks[0]) : ""}</span>
          <span>Bu hafta: {weekly[weekly.length - 1] ?? 0}</span>
        </div>
      </section>
      <div className="grid grid-cols-2 gap-x-8 gap-y-5">
        <BarList title="Kaynağa göre" rows={rep.bySource ?? []} labelOf={(v) => label(sourceLabels, v)} />
        <BarList title="Role göre" rows={rep.byRole ?? []} labelOf={(v) => (v ? label(roleLabels, v) : "Sınıflandırılmadı")} />
        <BarList title="Çalışma türüne göre" rows={rep.byType ?? []} labelOf={(v) => label(typeLabels, v)} />
        <BarList title="Çalışma şekline göre" rows={rep.byRemote ?? []} labelOf={(v) => label(remoteLabels, v)} />
        <BarList title="Şehre göre (ilk 10)" rows={rep.byCity ?? []} labelOf={(v) => v || "Belirtilmemiş"} className="col-span-2" />
      </div>
      {(rep.closing ?? []).length > 0 && (
        <section className="border-t border-grid pt-4">
          <h3 className="mb-2 text-[15px] font-bold">Yakında kapanıyor</h3>
          <ul className="border-t border-grid text-[13px]">
            {(rep.closing ?? []).map((c) => (
              <li key={c.id}>
                <button
                  type="button"
                  onClick={() => onOpenJob(c.id, c.title)}
                  title="Gelen Kutusu'nda aç"
                  className="flex w-full cursor-default items-center gap-3 border-b border-grid px-1 py-1.5 text-left hover:bg-hover"
                >
                  <span className="w-[72px] shrink-0 text-right font-semibold">{c.daysLeft === 0 ? "Bugün" : `${c.daysLeft} gün`}</span>
                  <span className="flex min-w-0 flex-1 gap-3 truncate">
                    <span className="shrink-0 font-semibold">{c.company}</span>
                    <span className="truncate text-muted">{c.title}</span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
