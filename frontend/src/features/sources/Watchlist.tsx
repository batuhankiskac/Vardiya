import { useCallback, useEffect, useState } from "react";
import { AlertCircle, Bell, BellOff } from "lucide-react";
import { SourceService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";

interface Props {
  /** Changes whenever fetch activity changes, so open-job counts stay current. */
  refreshKey: string;
}

/** Watched employers with their open-job counts; toggled from a job's detail pane. */
export function Watchlist({ refreshKey }: Props) {
  const [rows, setRows] = useState<model.WatchedCompany[]>([]);
  const [error, setError] = useState("");

  const load = useCallback(() => {
    SourceService.Watchlist()
      .then((r) => {
        setRows(r ?? []);
        setError("");
      })
      .catch((e) => setError(errText(e)));
  }, []);

  useEffect(load, [load, refreshKey]);

  const remove = (w: model.WatchedCompany) => {
    SourceService.UnwatchCompany(w.slug)
      .then(() => {
        toast(`${w.name || w.slug} takipten çıkarıldı`, "info");
        load();
      })
      .catch((e) => setError(errText(e)));
  };

  return (
    <section className="border-b border-grid px-6 py-4">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h2 className="text-[18px] font-bold">Takip edilen şirketler</h2>
        <span className="text-[12px] text-subtle">Yeni ilan açılınca bildirim gelir</span>
        <span className="ml-auto text-[12px] text-muted">{rows.length} şirket</span>
      </div>
      {error && (
        <div className="mt-2 flex items-start gap-1.5 text-[13px] text-risk">
          <AlertCircle size={13} className="mt-0.5 shrink-0" />
          <span className="selectable">{error}</span>
        </div>
      )}
      {rows.length === 0 ? (
        <div className="mt-3 flex items-start gap-2 border-l-2 border-grid pl-3 text-[13px] text-muted">
          <Bell size={14} className="mt-0.5 shrink-0" />
          <span>
            Henüz takip edilen şirket yok. Bir ilanın ayrıntısındaki <span className="font-semibold text-ink">Şirketi takip et</span>{" "}
            düğmesiyle şirket ekleyebilirsin; yeni ilan açılınca burada görünür ve bildirim gelir.
          </span>
        </div>
      ) : (
        <table className="mt-2 w-full border-collapse text-[13px]">
          <thead>
            <tr className="text-left text-[12px] font-semibold text-muted">
              <th className="py-1.5 pr-2 font-semibold">Şirket</th>
              <th className="px-2 py-1.5 text-right font-semibold">Açık ilan</th>
              <th className="py-1.5 pl-2" />
            </tr>
          </thead>
          <tbody>
            {rows.map((w) => (
              <tr key={w.slug} className="border-t border-grid">
                <td className="py-1.5 pr-2">
                  <span className="font-semibold">{w.name || w.slug}</span>
                </td>
                <td className="num px-2 py-1.5 text-right">{w.openJobs.toLocaleString("tr-TR")}</td>
                <td className="py-1.5 pl-2 text-right">
                  <Button size="sm" variant="ghost" onClick={() => remove(w)} title="Bu şirketi takipten çıkar">
                    <BellOff size={12} />
                    Takipten çıkar
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
