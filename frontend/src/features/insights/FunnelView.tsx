import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { EmptyState } from "../../components/EmptyState";
import { errText } from "../../lib/errors";
import { label, roleLabels, sourceLabels } from "../../lib/labels";
import { Stat } from "./charts";

const pct = (v: number) => `%${Math.round(v * 100)}`;

interface OutcomeRow {
  key: string;
  label: string;
  applied: number;
  interviewOrOffer: number;
  rejected: number;
  offer: number;
}

function OutcomeTable({ title, labelHeader, rows, hint }: { title: string; labelHeader: string; rows: OutcomeRow[]; hint?: string }) {
  return (
    <section>
      <h3 className="mb-0.5 text-[15px] font-bold">{title}</h3>
      {hint && <p className="mb-2 text-[12px] text-subtle">{hint}</p>}
      <table className="w-full text-left text-[12px]">
        <thead>
          <tr className="text-muted">
            <th className="border-b border-grid py-1.5 pr-3 font-semibold">{labelHeader}</th>
            <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Başvuru</th>
            <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Mülakat/Teklif</th>
            <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Red</th>
            <th className="border-b border-grid py-1.5 pl-2 text-right font-semibold">Teklif</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key} className="border-b border-grid">
              <td className="max-w-[12rem] truncate py-1.5 pr-3" title={r.label}>
                {r.label}
              </td>
              <td className="num px-2 py-1.5 text-right">{r.applied}</td>
              <td className="num px-2 py-1.5 text-right">{r.interviewOrOffer}</td>
              <td className="num px-2 py-1.5 text-right">{r.rejected}</td>
              <td className="num py-1.5 pl-2 text-right">{r.offer}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

function groupRows(groups: insights.FunnelGroup[] | null, labelOf: (v: string) => string): OutcomeRow[] {
  return (groups ?? []).map((g) => ({
    key: g.value,
    label: labelOf(g.value),
    applied: g.applied,
    interviewOrOffer: g.interviewOrOffer,
    rejected: g.rejected,
    offer: g.offer,
  }));
}

const stages: Array<{ key: keyof insights.FunnelTotals; label: string }> = [
  { key: "saved", label: "Kaydedildi" },
  { key: "preparing", label: "Hazırlanıyor" },
  { key: "applied", label: "Başvuruldu" },
  { key: "interview", label: "Mülakat" },
  { key: "offer", label: "Teklif" },
  { key: "rejected", label: "Reddedildi" },
];

export function FunnelView({ active, onOpenInbox }: { active: boolean; onOpenInbox?: () => void }) {
  const [rep, setRep] = useState<insights.FunnelReport | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!active) return;
    let alive = true;
    InsightsService.Funnel()
      .then((r) => {
        if (!alive) return;
        setRep(r);
        setError("");
      })
      .catch((e) => alive && setError(errText(e)));
    return () => {
      alive = false;
    };
  }, [active]);

  if (error) return <p className="selectable py-4 text-[13px] text-risk">Huni verisi yüklenemedi: {error}</p>;
  if (!rep)
    return (
      <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
        <Loader2 size={14} className="animate-spin" />
        Yükleniyor…
      </div>
    );

  const t = rep.totals;
  const stageMax = Math.max(1, ...stages.map((s) => Number(t[s.key] ?? 0)));
  const advice = rep.thresholdAdvice;
  const candidates = advice?.candidates ?? [];
  const buckets = rep.scoreBuckets ?? [];

  return (
    <div className="space-y-5">
      <p className="text-[12px] text-subtle">
        Aşamalar, bir ilanın geçmişte ulaştığı tüm durumları sayar (şu anki durum ve durum geçmişi). Oranlar başvurulan ilan sayısına göredir.
      </p>

      <div className="grid grid-cols-4 gap-6">
        <Stat label="Keşfedilen ilan" value={t.discovered} />
        <Stat label="Başvurulan ilan" value={t.applied} />
        <Stat label="Yanıt (mülakat, teklif veya red)" value={t.responses} hint={`${pct(t.responseRate)} başvuruya göre`} />
        <Stat label="Teklif" value={t.offer} hint={`${pct(t.offerRate)} başvuruya göre`} />
      </div>

      <section className="border-t border-grid pt-4">
        <h3 className="mb-2 text-[15px] font-bold">Aşama dönüşümü</h3>
        <div className="grid grid-cols-6 gap-4">
          {stages.map((s) => {
            const count = Number(t[s.key] ?? 0);
            return (
              <div key={s.key} className="border-t border-grid pt-2">
                <div className="num text-[18px] leading-tight font-bold">{count}</div>
                <div className="text-[12px] text-muted">{s.label}</div>
                <div className="mt-1 h-1.5 overflow-hidden bg-hover">
                  <span className="block h-full bg-lacivert" style={{ width: `${Math.max(2, (count / stageMax) * 100)}%` }} />
                </div>
              </div>
            );
          })}
        </div>
        <div className="mt-3 flex flex-wrap gap-x-6 gap-y-1 text-[12px] text-muted">
          <span>
            Yanıt oranı: <span className="num text-ink">{pct(t.responseRate)}</span>
          </span>
          <span>
            Mülakat oranı: <span className="num text-ink">{pct(t.interviewRate)}</span>
          </span>
          <span>
            Teklif oranı: <span className="num text-ink">{pct(t.offerRate)}</span>
          </span>
        </div>
      </section>

      {!rep.hasData ? (
        <div className="flex min-h-[320px]">
          <EmptyState
            title="Huni için başvuru verisi yok"
            hint="İlanları Kaydedildi, Başvuruldu, Mülakat ya da Teklif olarak işaretledikçe huni ve oranlar burada dolar."
            action={onOpenInbox ? { label: "Gelen Kutusu'na git", onClick: onOpenInbox } : undefined}
          />
        </div>
      ) : (
        <>
          <section className="border-t border-grid pt-4">
            <div className="flex flex-wrap items-baseline gap-2">
              <h3 className="text-[15px] font-bold">Eşik önerisi</h3>
              {advice?.recommended !== null && advice?.recommended !== undefined && (
                <Badge tone="accent">Önerilen eşik: {advice.recommended}</Badge>
              )}
            </div>
            <p className="mt-1 selectable text-[13px] text-muted">{advice?.reason}</p>
            <p className="mt-1 text-[12px] text-subtle">
              Öneri, başvurulan ve puanı olan ilanların sonuçlarına bakar; en az {advice?.minSample ?? 10} örnek olmadan eşik önermez. Puan ağırlıklarını Profil &gt; Eşleştirme ayarlarından kalibre edebilirsin.
            </p>
            {candidates.length > 0 && (
              <details className="mt-2 text-[13px]">
                <summary className="cursor-default rounded-sm text-muted hover:text-ink">Aday eşikler ({candidates.length})</summary>
                <table className="mt-2 w-full text-left text-[12px]">
                  <thead>
                    <tr className="text-muted">
                      <th className="border-b border-grid py-1.5 pr-3 font-semibold">Eşik</th>
                      <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Örnek</th>
                      <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Mülakat/Teklif</th>
                      <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Red</th>
                      <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Teklif</th>
                      <th className="border-b border-grid py-1.5 pl-2 text-right font-semibold">Pozitif oran</th>
                    </tr>
                  </thead>
                  <tbody>
                    {candidates.map((c) => (
                      <tr key={c.threshold} className="border-b border-grid">
                        <td className="num py-1.5 pr-3">{c.threshold}+</td>
                        <td className="num px-2 py-1.5 text-right">{c.sample}</td>
                        <td className="num px-2 py-1.5 text-right">{c.interviewOrOffer}</td>
                        <td className="num px-2 py-1.5 text-right">{c.rejected}</td>
                        <td className="num px-2 py-1.5 text-right">{c.offer}</td>
                        <td className="num py-1.5 pl-2 text-right">{c.sample > 0 ? pct(c.positiveRate) : "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </details>
            )}
          </section>

          <section className="border-t border-grid pt-4">
            <h3 className="mb-0.5 text-[15px] font-bold">Puana göre sonuçlar</h3>
            <p className="mb-2 text-[12px] text-subtle">
              Yalnızca başvurulmuş ve puanı olan ilanlar ({rep.appliedWithScore} ilan).
            </p>
            {rep.appliedWithScore === 0 ? (
              <p className="text-[13px] text-muted">
                Başvurulmuş ilanların henüz eşleşme puanı yok. Gelen Kutusu'nda “Eşleştir” çalıştırınca bu tablo dolar.
                {onOpenInbox && (
                  <Button size="sm" variant="outline" className="ml-2" onClick={onOpenInbox}>
                    Gelen Kutusu'na git
                  </Button>
                )}
              </p>
            ) : (
              <table className="w-full text-left text-[12px]">
                <thead>
                  <tr className="text-muted">
                    <th className="border-b border-grid py-1.5 pr-3 font-semibold">Puan aralığı</th>
                    <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Başvuru</th>
                    <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Mülakat/Teklif</th>
                    <th className="border-b border-grid px-2 py-1.5 text-right font-semibold">Red</th>
                    <th className="border-b border-grid py-1.5 pl-2 text-right font-semibold">Teklif</th>
                  </tr>
                </thead>
                <tbody>
                  {buckets.map((b) => (
                    <tr key={b.label} className="border-b border-grid">
                      <td className="num py-1.5 pr-3">{b.label}</td>
                      <td className="num px-2 py-1.5 text-right">{b.applied}</td>
                      <td className="num px-2 py-1.5 text-right">{b.interviewOrOffer}</td>
                      <td className="num px-2 py-1.5 text-right">{b.rejected}</td>
                      <td className="num py-1.5 pl-2 text-right">{b.offer}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </section>

          <div className="grid grid-cols-2 gap-x-8 gap-y-5 border-t border-grid pt-4">
            <OutcomeTable
              title="Kaynağa göre"
              labelHeader="Kaynak"
              rows={groupRows(rep.bySource, (v) => label(sourceLabels, v) || "Belirtilmemiş")}
            />
            <OutcomeTable
              title="Role göre"
              labelHeader="Rol"
              rows={groupRows(rep.byRole, (v) => (v ? label(roleLabels, v) : "Sınıflandırılmadı"))}
            />
          </div>
          {((rep.bySource ?? []).length === 0 || (rep.byRole ?? []).length === 0) && (
            <p className="text-[12px] text-subtle">Bu grup için henüz başvuru veya sonuç verisi yok.</p>
          )}
        </>
      )}
    </div>
  );
}
