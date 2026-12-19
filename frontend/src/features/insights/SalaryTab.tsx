import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { Select } from "../../components/ui/select";
import { EmptyState } from "../../components/EmptyState";
import { errText } from "../../lib/errors";
import { label, roleLabels } from "../../lib/labels";
import { formatAmount } from "../../lib/salary";
import { Stat } from "./charts";

const scopes = [
  { value: "prefs", label: "Tercihlerime uyan ilanlar" },
  { value: "all", label: "Tüm açık ilanlar" },
];

interface Props {
  active: boolean;
  onOpenJob: (id: number, title: string) => void;
  onOpenInbox?: () => void;
}

/** One quiet bar: the middle half of the postings (P25-P75) against the table's largest value, with a tick at the median. */
function RangeBar({ g, top }: { g: insights.SalaryGroup; top: number }) {
  const lo = g.hasIqr ? g.p25 : g.min;
  const hi = g.hasIqr ? g.p75 : g.max;
  const pct = (v: number) => `${Math.min(100, (v / top) * 100)}%`;
  return (
    <span className="relative block h-2 bg-hover" aria-hidden>
      <span className="absolute inset-y-0 bg-lacivert/70" style={{ left: pct(lo), width: `max(2px, calc(${pct(hi)} - ${pct(lo)}))` }} />
      <span className="absolute inset-y-[-2px] w-px bg-ink" style={{ left: pct(g.median) }} />
    </span>
  );
}

function GroupTable({ title, groups, keyLabel, onOpenJob, note }: { title: string; groups: insights.SalaryGroup[]; keyLabel: (k: string) => string; onOpenJob: Props["onOpenJob"]; note?: string }) {
  const [open, setOpen] = useState<string | null>(null);
  if (groups.length === 0) return null;
  const top = Math.max(1, ...groups.map((g) => g.max));
  return (
    <section className="border-t border-grid pt-4">
      <h3 className="text-[15px] font-bold">{title}</h3>
      {note && <p className="mb-2 text-[12px] text-subtle">{note}</p>}
      <div className="mt-2 grid grid-cols-[minmax(0,12rem)_3.5rem_6.5rem_minmax(0,11rem)_1fr] items-center gap-x-3 border-b border-grid pb-1 text-[12px] text-muted">
        <span>{title.startsWith("Şehre") ? "Şehir" : "Rol"}</span>
        <span className="text-right">İlan</span>
        <span className="text-right">Ortanca / ay</span>
        <span>{groups.some((g) => g.hasIqr) ? "Orta yarısı" : "Aralık"}</span>
        <span />
      </div>
      <ul>
        {groups.map((g) => {
          const id = g.key || "_";
          const isOpen = open === id;
          return (
            <li key={id} className="border-b border-grid text-[13px]">
              <button
                type="button"
                aria-expanded={isOpen}
                onClick={() => setOpen(isOpen ? null : id)}
                className="grid w-full cursor-default grid-cols-[minmax(0,12rem)_3.5rem_6.5rem_minmax(0,11rem)_1fr] items-center gap-x-3 px-0 py-1.5 text-left hover:bg-hover"
              >
                <span className="truncate font-semibold">{keyLabel(g.key)}</span>
                <span className="num text-right">{g.count}</span>
                <span className="text-right font-semibold">{formatAmount(g.median, g.currency)}</span>
                <span className="truncate text-[12px] text-muted">
                  {g.count === 1 ? "tek ilan" : `${formatAmount(g.hasIqr ? g.p25 : g.min, g.currency)} – ${formatAmount(g.hasIqr ? g.p75 : g.max, g.currency)}`}
                </span>
                <RangeBar g={g} top={top} />
              </button>
              {isOpen && (
                <ul className="mb-2 ml-3 border-l border-grid">
                  {(g.jobs ?? []).map((j) => (
                    <li key={j.id}>
                      <button
                        type="button"
                        onClick={() => onOpenJob(j.id, j.title)}
                        title="Gelen Kutusu'nda aç"
                        className="flex w-full cursor-default items-baseline gap-3 px-3 py-1 text-left hover:bg-hover"
                      >
                        <span className="w-[88px] shrink-0 text-right text-[12px] font-semibold">{formatAmount(j.monthly, g.currency)}</span>
                        <span className="min-w-0 flex-1 truncate">
                          <span className="font-semibold">{j.company}</span> <span className="text-muted">{j.title}</span>
                        </span>
                        <span className="max-w-[40%] shrink-0 truncate text-[12px] text-subtle" title="İlanda yazdığı gibi">
                          {j.text}
                        </span>
                      </button>
                    </li>
                  ))}
                  {g.count > (g.jobs ?? []).length && <li className="px-3 py-1 text-[12px] text-subtle">En yüksek {(g.jobs ?? []).length} ilan gösteriliyor.</li>}
                </ul>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

export function SalaryTab({ active, onOpenJob, onOpenInbox }: Props) {
  const [scope, setScope] = useState("prefs");
  const [rep, setRep] = useState<insights.SalaryReport | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!active) return;
    let alive = true;
    InsightsService.Salary(scope, 0)
      .then((r) => {
        if (!alive) return;
        setRep(r);
        setError("");
      })
      .catch((e) => alive && setError(errText(e)));
    return () => {
      alive = false;
    };
  }, [active, scope]);

  const roleName = (k: string) => (k ? label(roleLabels, k) : "Sınıflandırılmadı");
  const foreign = rep?.foreign ?? [];
  const currencies = Array.from(new Set(foreign.map((g) => g.currency)));

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-2">
        <Select className="w-[230px]" value={scope} onValueChange={setScope} options={scopes} />
        <span className="text-[12px] text-subtle">Yalnız maaş yazan ilanlardan; Türkiye'de ilanların çoğu maaş yazmaz.</span>
      </div>

      {error && <p className="selectable text-[13px] text-risk">Maaş verisi yüklenemedi: {error}</p>}
      {!rep && !error && (
        <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
          <Loader2 size={14} className="animate-spin" />
          Yükleniyor…
        </div>
      )}

      {rep && rep.jobs === 0 && (
        <div className="flex min-h-[260px]">
          <EmptyState
            title="Bu kapsamda ilan yok"
            hint="Tercihlerini genişlet ya da 'Tüm açık ilanlar'ı seç; ilan çekince maaş bilgisi burada görünür."
            action={onOpenInbox ? { label: "Gelen Kutusu'na git", onClick: onOpenInbox } : undefined}
          />
        </div>
      )}

      {rep && rep.jobs > 0 && (
        <>
          <div className="grid grid-cols-3 gap-6">
            <Stat label="Maaş yazan ilan" value={rep.withPay} hint={`${rep.jobs} ilan içinde`} />
            <Stat label="Kapsam" value={`%${(rep.coverage * 100).toLocaleString("tr-TR", { maximumFractionDigits: 1 })}`} hint="ilanların maaş yazan payı" />
            <Stat label="İstatistiğe giren" value={rep.used} hint={rep.dropped > 0 ? `${rep.dropped} okunamayan ya da aykırı tutar dışarıda` : undefined} />
          </div>

          {rep.used === 0 && (
            <p className="text-[13px] text-muted">
              Bu kapsamdaki ilanların hiçbirinde okunabilir bir maaş yok. Maaş bilgisi çoğunlukla ilan metninde yazmaz; yazdığında burada görünür.
            </p>
          )}

          <GroupTable title="Role göre (TL, aylık)" groups={rep.byRole ?? []} keyLabel={roleName} onOpenJob={onOpenJob} />
          <GroupTable title="Şehre göre (TL, aylık)" groups={rep.byCity ?? []} keyLabel={(k) => k} onOpenJob={onOpenJob} note="Şehri belli olmayan (uzaktan) ilanlar bu tabloda yok." />

          {currencies.map((cur) => (
            <GroupTable
              key={cur}
              title={`Yabancı para: ${cur} (aylık)`}
              groups={foreign.filter((g) => g.currency === cur)}
              keyLabel={roleName}
              onOpenJob={onOpenJob}
              note="Döviz TL'ye çevrilmedi; ayrı gösteriliyor."
            />
          ))}

          <section className="border-t border-grid pt-4 text-[12px] leading-relaxed text-subtle">
            <p>
              Ortanca ve orta yarısı (25.–75. yüzdelik) ilan başına aylık brüt karşılıktan hesaplanır; aralık yazan ilanda orta nokta alınır. En az 4 ilan olmayan satırda
              yüzdelik yerine en düşük–en yüksek gösterilir.
            </p>
            <p className="mt-1">
              Varsayımlar: yıllık tutar 12'ye bölünür, saatlik tutar × 195 saat, günlük tutar × 22 gün.
              {rep.netConverted > 0 && ` Net yazılan ${rep.netConverted} TL tutar yaklaşık ×1,25 ile brüte çevrildi (vergi dilimi nedeniyle kaba bir tahmin).`} "Asgari ücret"
              yazan ilanlar {rep.minWageYear} net asgari ücretine ({formatAmount(rep.minWageNet, "TRY")}) çözülür.
            </p>
          </section>
        </>
      )}
    </div>
  );
}
