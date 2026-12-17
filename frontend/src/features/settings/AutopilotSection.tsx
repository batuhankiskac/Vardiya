import { useCallback, useEffect, useState } from "react";
import { AutopilotService, autopilot } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { errText } from "../../lib/errors";
import { relativeTime } from "../../lib/format";

function Num({ label, hint, value, min, max, onChange }: { label: string; hint: string; value: number; min: number; max: number; onChange: (n: number) => void }) {
  return (
    <div className="flex flex-wrap items-center gap-x-6 gap-y-1.5 border-b border-grid py-2.5 last:border-0">
      <div className="min-w-[220px] flex-1">
        <div className="text-[13px] font-semibold">{label}</div>
        <div className="text-[12px] text-subtle">{hint}</div>
      </div>
      <Input
        type="number"
        className="w-[90px] shrink-0 text-right"
        min={min}
        max={max}
        value={value}
        onChange={(e) => onChange(Number.isNaN(e.target.valueAsNumber) ? 0 : e.target.valueAsNumber)}
      />
    </div>
  );
}

/** Settings → Otomatik pilot: on/off, daily call caps, notification toggle and today's usage. */
export function AutopilotSection() {
  const [s, setS] = useState<autopilot.Settings | null>(null);
  const [saved, setSaved] = useState<autopilot.Settings | null>(null);
  const [status, setStatus] = useState<autopilot.Status | null>(null);
  const [msg, setMsg] = useState("");

  const load = useCallback(() => {
    Promise.all([AutopilotService.Settings(), AutopilotService.Status()])
      .then(([cfg, st]) => {
        setS(cfg);
        setSaved(cfg);
        setStatus(st);
      })
      .catch((e) => setMsg(errText(e)));
  }, []);
  useEffect(load, [load]);

  if (!s || !saved) return <div className="text-[12px] text-subtle">{msg || "Yükleniyor…"}</div>;
  const dirty = JSON.stringify({ ...s, enabledAt: "" }) !== JSON.stringify({ ...saved, enabledAt: "" });

  const save = (next: autopilot.Settings) =>
    AutopilotService.SaveSettings(next)
      .then((r) => {
        setS(r);
        setSaved(r);
        setMsg("Kaydedildi");
        return AutopilotService.Status().then(setStatus);
      })
      .catch((e) => setMsg(errText(e)));

  return (
    <div className="space-y-3">
      <div className="border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[12px] leading-relaxed">
        Her ilan çekiminden sonra yalnızca <b>yeni</b> ilanlar işlenir: önce yerel filtreler ve anahtar kelime ön elemesi, sonra (yalnız makul görünenler için)
        ayrıştırma, ardından tercih filtreleri tekrar ve en iyi ilanlar için LLM puanlaması. Aşağıdaki günlük sınırlar aşılmaz; sınır dolunca iş ertesi gün
        (İstanbul saatiyle gece yarısı) devam eder. Açmadan önce var olan ilanlara dokunulmaz.
      </div>
      <label className="flex cursor-default items-start gap-2 border-y border-grid py-3 text-[13px]">
        <input type="checkbox" className="mt-0.5" checked={s.enabled} onChange={(e) => save({ ...s, enabled: e.target.checked })} />
        <span>
          Otomatik pilot
          <span className="block text-[12px] text-muted">
            {s.enabled ? "Açık. " : "Kapalı. "}Açıkken yeni ilanların ayrıştırılması bu bütçeyle yapılır ("yeni ilanları otomatik ayrıştır" ayarı devre dışı kalır).
            {s.enabled && s.enabledAt && ` Başlangıç: ${relativeTime(s.enabledAt)}.`}
          </span>
        </span>
      </label>
      <div className="border-y border-grid">
        <Num label="Günlük ayrıştırma sınırı" hint="Bir günde en fazla bu kadar ilan LLM ile ayrıştırılır (0 = hiç)" value={s.maxExtractPerDay} min={0} max={1000} onChange={(n) => setS({ ...s, maxExtractPerDay: n })} />
        <Num label="Günlük puanlama sınırı" hint="Bir günde en fazla bu kadar ilan LLM ile puanlanır (0 = hiç)" value={s.maxRerankPerDay} min={0} max={1000} onChange={(n) => setS({ ...s, maxRerankPerDay: n })} />
        <Num label="Tur başına puanlanacak ilan" hint="Her çalışmada ön elemeden geçen en iyi bu kadar ilan puanlanır" value={s.rerankTopK} min={1} max={100} onChange={(n) => setS({ ...s, rerankTopK: n })} />
        <label className="flex cursor-default items-center gap-2 py-2.5 text-[13px]">
          <input type="checkbox" checked={s.notify} onChange={(e) => setS({ ...s, notify: e.target.checked })} />
          <span>
            "N yeni uygun ilan" bildirimi gönder
            <span className="block text-[12px] text-subtle">Eşik, Profil ekranındaki eşleştirme ayarlarında yer alan uygunluk eşiğidir ({status?.threshold ?? 60}). Aynı ilan için bir kez bildirilir.</span>
          </span>
        </label>
      </div>
      {status && (
        <div className="text-[12px] text-muted">
          <span className="mr-4">Bugün ayrıştırma {status.extract.used}/{status.extract.cap}</span>
          <span>Bugün puanlama {status.rerank.used}/{status.rerank.cap}</span>
          {status.waiting && <span className="ml-2 text-warning">{status.waiting}</span>}
        </div>
      )}
      <div className="flex items-center gap-2">
        <Button variant={dirty ? "primary" : "outline"} disabled={!dirty} onClick={() => save(s)}>
          Kaydet
        </Button>
        {msg && <span className="text-[12px] text-muted">{msg}</span>}
      </div>
    </div>
  );
}
