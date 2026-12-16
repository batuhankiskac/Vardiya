import { useEffect, useState } from "react";
import { BookOpen, Check, Loader2, TrendingDown, TrendingUp } from "lucide-react";
import { InsightsService, insights } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { Sparkline, Stat } from "./charts";

const scopes = [
  { value: "prefs", label: "Tercihlerime uyan ilanlar" },
  { value: "top", label: "En iyi eşleşen ilanlar" },
  { value: "all", label: "Tüm açık ilanlar" },
];

interface Props {
  active: boolean;
  /** Open the learning plan of a skill (switches tab and generates). */
  onPlan: (skill: string, demand: number) => void;
}

function Trend({ s }: { s: insights.SkillStat }) {
  if (!s.trendKnown) return <span className="text-[11px] text-subtle">—</span>;
  const pp = s.trendPp;
  if (Math.abs(pp) < 1) return <span className="text-[11px] text-subtle">sabit</span>;
  const up = pp > 0;
  return (
    <span className={up ? "inline-flex items-center gap-0.5 text-[11px] text-success" : "inline-flex items-center gap-0.5 text-[11px] text-danger"} title="Son 4 hafta ile önceki 4 hafta arasındaki pay farkı (yüzde puanı)">
      {up ? <TrendingUp size={11} /> : <TrendingDown size={11} />}
      {up ? "+" : ""}
      {pp.toFixed(0)} p
    </span>
  );
}

export function SkillsTab({ active, onPlan }: Props) {
  const [scope, setScope] = useState("prefs");
  const [topN, setTopN] = useState(50);
  const [rep, setRep] = useState<insights.DemandReport | null>(null);
  const [error, setError] = useState("");
  const [showAll, setShowAll] = useState(false);

  useEffect(() => {
    if (!active) return;
    let alive = true;
    InsightsService.Skills(scope, topN)
      .then((r) => {
        if (!alive) return;
        setRep(r);
        setError("");
      })
      .catch((e) => alive && setError(errText(e)));
    return () => {
      alive = false;
    };
  }, [active, scope, topN]);

  const skills = rep?.skills ?? [];
  const max = Math.max(1, ...skills.map((s) => s.count));
  const rows = showAll ? skills : skills.slice(0, 25);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <Select className="w-[230px]" value={scope} onValueChange={setScope} options={scopes} />
        {scope === "top" && (
          <Select
            className="w-[110px]"
            value={String(topN)}
            onValueChange={(v) => setTopN(Number(v))}
            options={[20, 50, 100, 200].map((n) => ({ value: String(n), label: `İlk ${n}` }))}
          />
        )}
        <span className="text-[11.5px] text-subtle">Sayılar, ayrıştırılmış ilanlardaki aranan ve artı olacak yeteneklerden gelir; yapay zekâ kullanılmaz.</span>
      </div>

      {error && <p className="selectable text-[12px] text-danger">{error}</p>}
      {!rep && !error && (
        <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
          <Loader2 size={14} className="animate-spin" />
          Yükleniyor…
        </div>
      )}

      {rep && (
        <>
          <div className="grid grid-cols-3 gap-3">
            <Stat label="Kapsamdaki ilan" value={rep.jobs} />
            <Stat label="Yeteneği ayrıştırılmış" value={rep.withSkills} hint={rep.jobs > rep.withSkills ? "Gelen Kutusu'ndan ayrıştır" : undefined} />
            <Stat label="Farklı yetenek" value={skills.length} />
          </div>
          {rep.scope === "top" && rep.jobs === 0 && <p className="text-[12.5px] text-muted">Henüz puanlanmış ilan yok: Gelen Kutusu'nda "Eşleştir" çalıştır.</p>}
          {!rep.hasProfile && <p className="rounded-md bg-warning/10 px-3 py-2 text-[12.5px] text-warning">Profilin boş: hangi yeteneklere sahip olduğun karşılaştırılamıyor.</p>}

          {rep.hasProfile && (rep.missing ?? []).length > 0 && (
            <section className="rounded-lg border border-border bg-panel/60 px-3.5 py-3">
              <h3 className="mb-0.5 text-[11px] font-semibold tracking-wide text-subtle uppercase">En çok aranan, profilinde olmayanlar</h3>
              <p className="mb-2 text-[11.5px] text-subtle">Bir beceri için öneri niteliğinde 2-6 haftalık öğrenme planı oluşturabilirsin.</p>
              <ul className="divide-y divide-border">
                {(rep.missing ?? []).slice(0, 8).map((s) => (
                  <li key={s.key} className="flex items-center gap-2 py-1.5 text-[12.5px]">
                    <span className="min-w-0 flex-1 truncate font-medium">{s.name}</span>
                    <span className="shrink-0 text-[11.5px] text-muted">
                      {s.count} ilan · %{Math.round(s.share * 100)}
                    </span>
                    <Trend s={s} />
                    <Button size="sm" variant="outline" onClick={() => onPlan(s.name, s.count)}>
                      <BookOpen size={12} />
                      Öğrenme planı
                    </Button>
                  </li>
                ))}
              </ul>
            </section>
          )}

          <section className="rounded-lg border border-border bg-panel/60 px-3.5 py-3">
            <h3 className="mb-2 text-[11px] font-semibold tracking-wide text-subtle uppercase">Aranan yetenekler</h3>
            {skills.length === 0 && <p className="text-[12.5px] text-subtle">Bu kapsamda ayrıştırılmış yetenek yok.</p>}
            <ul className="space-y-1">
              {rows.map((s) => (
                <li key={s.key} className="grid grid-cols-[minmax(0,11rem)_1fr_auto_auto_auto] items-center gap-3 text-[12.5px]">
                  <span className="truncate font-medium" title={s.name}>
                    {s.name}
                  </span>
                  <span className="flex h-2 overflow-hidden rounded bg-hover" title={`${s.required} zorunlu, ${s.nice} artı`}>
                    <span className="block h-full bg-accent/80" style={{ width: `${(s.required / max) * 100}%` }} />
                    <span className="block h-full bg-accent/35" style={{ width: `${(s.nice / max) * 100}%` }} />
                  </span>
                  <span className="w-[5.5rem] text-right text-[11.5px] text-muted tabular-nums">
                    {s.count} ilan · %{Math.round(s.share * 100)}
                  </span>
                  <span className="flex w-[8.5rem] items-center justify-end gap-1.5">
                    <Sparkline values={s.weekly ?? []} width={56} height={16} title="Haftalık ilan sayısı (12 hafta)" />
                    <Trend s={s} />
                  </span>
                  {rep.hasProfile ? (
                    s.inProfile ? (
                      <Badge tone="success" title={(s.factIds ?? []).join(", ")}>
                        <Check size={10} className="mr-0.5" />
                        Var
                      </Badge>
                    ) : (
                      <Badge tone="warning">Eksik</Badge>
                    )
                  ) : (
                    <span />
                  )}
                </li>
              ))}
            </ul>
            {skills.length > 25 && (
              <Button size="sm" variant="ghost" className="mt-2" onClick={() => setShowAll((v) => !v)}>
                {showAll ? "İlk 25'i göster" : `Tümünü göster (${skills.length})`}
              </Button>
            )}
            <p className="mt-2 text-[11px] text-subtle">Koyu çubuk: zorunlu, açık çubuk: artı olacak. "Var" rozetinin üzerine gelince profildeki kanıt ID'leri görünür.</p>
          </section>
        </>
      )}
    </div>
  );
}
