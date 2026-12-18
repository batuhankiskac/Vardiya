import { useEffect, useState } from "react";
import { InsightsService, MatchService, SettingsService, insights, matchModels, type ProviderView } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { Field } from "./fields";

type Settings = matchModels.Settings;
type Scoring = matchModels.ScoringConfig;
type ScoringText = Record<keyof Scoring, string>;

const defaultScoring: Scoring = { must: 3, should: 2, nice: 1, met: 1, partial: 0.5, unknown: 0.3, notMet: 0, cap: 60 };

function scoringToText(c: Scoring): ScoringText {
  return {
    must: String(c.must),
    should: String(c.should),
    nice: String(c.nice),
    met: String(c.met),
    partial: String(c.partial),
    unknown: String(c.unknown),
    notMet: String(c.notMet),
    cap: String(c.cap),
  };
}

function scoringFromText(t: ScoringText): { ok: true; value: Scoring } | { ok: false; error: string } {
  const parse = (raw: string): number | null => {
    const text = raw.trim();
    if (text === "") return null;
    const n = Number(text);
    return Number.isFinite(n) ? n : null;
  };
  const must = parse(t.must);
  const should = parse(t.should);
  const nice = parse(t.nice);
  if (must === null || should === null || nice === null || must <= 0 || should <= 0 || nice <= 0) {
    return { ok: false, error: "Puan ağırlıkları boş olamaz ve 0'dan büyük bir sayı olmalı." };
  }
  const met = parse(t.met);
  const partial = parse(t.partial);
  const unknown = parse(t.unknown);
  const notMet = parse(t.notMet);
  if (
    met === null || met < 0 || met > 1 ||
    partial === null || partial < 0 || partial > 1 ||
    unknown === null || unknown < 0 || unknown > 1 ||
    notMet === null || notMet < 0 || notMet > 1
  ) {
    return { ok: false, error: "Durum değerleri boş olamaz ve 0 ile 1 arasında olmalı (örn. 0,5)." };
  }
  const cap = parse(t.cap);
  if (cap === null || !Number.isInteger(cap) || cap < 1 || cap > 100) {
    return { ok: false, error: "Puan üst sınırı 1 ile 100 arasında bir tam sayı olmalı." };
  }
  return { ok: true, value: { must, should, nice, met, partial, unknown, notMet, cap } };
}

/** Matching knobs: threshold, rerank budget, provider class, embeddings and score calibration. */
export function MatchSettings() {
  const [s, setS] = useState<Settings | null>(null);
  const [scoringText, setScoringText] = useState<ScoringText | null>(null);
  const [providers, setProviders] = useState<ProviderView[]>([]);
  const [msg, setMsg] = useState("");
  const [msgError, setMsgError] = useState(false);
  const [busy, setBusy] = useState(false);
  const [funnel, setFunnel] = useState<insights.FunnelReport | null>(null);
  const [funnelError, setFunnelError] = useState("");

  const refreshFunnel = () =>
    InsightsService.Funnel()
      .then((r) => {
        setFunnel(r);
        setFunnelError("");
      })
      .catch((e) => setFunnelError(errText(e)));

  useEffect(() => {
    MatchService.GetSettings()
      .then((v) => {
        setS(v);
        setScoringText(scoringToText(v.scoring ?? defaultScoring));
      })
      .catch((e) => setMsg(errText(e)));
    SettingsService.Snapshot()
      .then((snap) => setProviders((snap.providers ?? []).filter((p) => p.kind === "openai")))
      .catch(() => {});
    refreshFunnel();
  }, []);

  if (!s || !scoringText) return <div className="text-[12px] text-muted">{msg || "Yükleniyor…"}</div>;

  const num = (v: string, fallback: number) => (v === "" || Number.isNaN(Number(v)) ? fallback : Number(v));
  const setScoring = (key: keyof Scoring, value: string) => setScoringText({ ...scoringText, [key]: value });
  const resetScoring = () => {
    setScoringText(scoringToText(defaultScoring));
    setMsg("Varsayılan puan ağırlıkları yüklendi; uygulamak için Kaydet'e bas.");
    setMsgError(false);
  };

  const save = async () => {
    const parsed = scoringFromText(scoringText);
    if (!parsed.ok) {
      setMsg(parsed.error);
      setMsgError(true);
      return;
    }
    setBusy(true);
    setMsg("");
    setMsgError(false);
    const scoring = parsed.value;
    const next: Settings = { ...s, scoring };
    try {
      await MatchService.SaveSettings(next);
    } catch (e) {
      setMsg(errText(e));
      setMsgError(true);
      setBusy(false);
      return;
    }
    setS(next);
    setScoringText(scoringToText(scoring));
    try {
      const res = await MatchService.RescoreRanked();
      const parts = [`${res.updated} ilanın puanı yeniden hesaplandı`];
      if (res.skipped) parts.push(`${res.skipped} atlandı`);
      if (res.failed) parts.push(`${res.failed} başarısız`);
      setMsg(`Kaydedildi. ${parts.join(", ")}.`);
      setMsgError(false);
    } catch (e) {
      setMsg(`Ayarlar kaydedildi, ancak puanlar yeniden hesaplanamadı: ${errText(e)}`);
      setMsgError(true);
    }
    await refreshFunnel();
    setBusy(false);
  };

  const advice = funnel?.thresholdAdvice;
  const recommended = advice?.recommended;

  return (
    <div className="max-w-[560px] space-y-4">
      <h2 className="text-[18px] font-bold">Eşleştirme ayarları</h2>
      <div className="grid grid-cols-2 gap-3">
        <Field label='"Sadece bana uygun" eşiği (0-100)'>
          <Input type="number" min={0} max={100} value={s.threshold} onChange={(e) => setS({ ...s, threshold: num(e.target.value, 60) })} />
        </Field>
        <Field label="Her çalıştırmada LLM ile puanlanacak ilan sayısı" hint="Ön elemeden geçenlerin en iyileri; seçili ilanlar bu sınıra takılmaz.">
          <Input type="number" min={1} max={500} value={s.topN} onChange={(e) => setS({ ...s, topN: num(e.target.value, 40) })} />
        </Field>
      </div>
      <Field label="Puanlamayı hangi görev sağlayıcısı yapsın?" hint="Toplu: ucuz ve hızlı (varsayılan). Kaliteli: daha güçlü model, daha yavaş. Sağlayıcıları Ayarlar > Yönlendirme'den seç.">
        <Select
          value={s.rerankClass}
          onValueChange={(v) => setS({ ...s, rerankClass: v })}
          options={[
            { value: "bulk", label: "Toplu işler" },
            { value: "quality", label: "Kaliteli işler" },
          ]}
        />
      </Field>
      <div className="space-y-2 border-y border-grid py-3">
        <div className="text-[13px] font-semibold">Ön eleme (yerel ve ücretsiz)</div>
        <p className="text-[12px] text-muted">
          Gömme (embedding) varsa profil ile ilan arasındaki kosinüs benzerliği, yoksa Türkçe/İngilizce anahtar kelime örtüşmesi (BM25) kullanılır. Otomatik kipte yerel Ollama'da bge-m3 aranır (localhost:11434).
        </p>
        <Field label="Kip">
          <Select
            value={s.embedding.mode}
            onValueChange={(v) => setS({ ...s, embedding: { ...s.embedding, mode: v } })}
            options={[
              { value: "auto", label: "Otomatik (Ollama bge-m3 varsa)" },
              { value: "provider", label: "OpenAI uyumlu sağlayıcı" },
              { value: "off", label: "Kapalı (anahtar kelime)" },
            ]}
          />
        </Field>
        {s.embedding.mode === "provider" && (
          <div className="grid grid-cols-2 gap-3">
            <Field label="Sağlayıcı">
              <Select
                value={s.embedding.providerId}
                onValueChange={(v) => setS({ ...s, embedding: { ...s.embedding, providerId: v } })}
                options={[{ value: "", label: "Seçilmedi" }, ...providers.map((p) => ({ value: p.id, label: p.name }))]}
              />
            </Field>
            <Field label="Gömme modeli">
              <Input value={s.embedding.model} placeholder="text-embedding-3-small" spellCheck={false} onChange={(e) => setS({ ...s, embedding: { ...s.embedding, model: e.target.value } })} />
            </Field>
          </div>
        )}
      </div>

      <div className="space-y-3 border-t border-grid pt-4">
        <div>
          <h3 className="text-[15px] font-bold">Puan ağırlıkları / kalibrasyon</h3>
          <p className="text-[12px] text-muted">
            Puan = 100 × Σ(ağırlık × durum) / Σ(ağırlık). "Tahmin" kaynaklı şartlar beklenen ağırlığıyla sayılır. Kaydettiğinde puanlı ilanların puanı yeniden hesaplanır; rubric satırları değişmez.
          </p>
        </div>
        <div className="grid grid-cols-3 gap-3">
          <Field label="Şart (must) ağırlığı">
            <Input type="number" min={0.1} step={0.1} value={scoringText.must} onChange={(e) => setScoring("must", e.target.value)} />
          </Field>
          <Field label="Beklenen (should) ağırlığı">
            <Input type="number" min={0.1} step={0.1} value={scoringText.should} onChange={(e) => setScoring("should", e.target.value)} />
          </Field>
          <Field label="Artı (nice) ağırlığı">
            <Input type="number" min={0.1} step={0.1} value={scoringText.nice} onChange={(e) => setScoring("nice", e.target.value)} />
          </Field>
        </div>
        <div className="grid grid-cols-4 gap-3">
          <Field label="Karşılandı (met)">
            <Input type="number" min={0} max={1} step={0.05} value={scoringText.met} onChange={(e) => setScoring("met", e.target.value)} />
          </Field>
          <Field label="Kısmen (partial)">
            <Input type="number" min={0} max={1} step={0.05} value={scoringText.partial} onChange={(e) => setScoring("partial", e.target.value)} />
          </Field>
          <Field label="Bilinmiyor (unknown)">
            <Input type="number" min={0} max={1} step={0.05} value={scoringText.unknown} onChange={(e) => setScoring("unknown", e.target.value)} />
          </Field>
          <Field label="Karşılanmadı (not met)">
            <Input type="number" min={0} max={1} step={0.05} value={scoringText.notMet} onChange={(e) => setScoring("notMet", e.target.value)} />
          </Field>
        </div>
        <div className="grid grid-cols-2 items-end gap-3">
          <Field label="Şart karşılanmazsa puan üst sınırı (1-100)" hint="Karşılanmayan bir şart olduğunda puan bu değeri geçemez.">
            <Input type="number" min={1} max={100} step={1} value={scoringText.cap} onChange={(e) => setScoring("cap", e.target.value)} />
          </Field>
          <div>
            <Button variant="outline" disabled={busy} onClick={resetScoring}>
              Varsayılanlara dön
            </Button>
          </div>
        </div>
      </div>

      <div className="space-y-2 border-t border-grid pt-4">
        <h3 className="text-[15px] font-bold">Huni ve eşik önerisi</h3>
        {funnelError && <p className="selectable text-[12px] text-risk">Huni verisi alınamadı: {funnelError}</p>}
        {!funnel && !funnelError && <p className="text-[12px] text-muted">Yükleniyor…</p>}
        {funnel && !funnel.hasData && (
          <p className="text-[13px] text-muted">Henüz başvuru verisi yok. İlanları Başvuruldu olarak işaretledikçe eşik önerisi burada oluşur.</p>
        )}
        {funnel && funnel.hasData && (
          <>
            <p className="selectable text-[13px] text-muted">{advice?.reason}</p>
            {recommended !== null && recommended !== undefined && (
              <div className="flex items-center gap-2">
                <Badge tone="accent">Önerilen eşik: {recommended}</Badge>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy || recommended === s.threshold}
                  onClick={() => setS({ ...s, threshold: recommended })}
                >
                  Eşiğe uygula
                </Button>
              </div>
            )}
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
                {(funnel.scoreBuckets ?? []).map((b) => (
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
          </>
        )}
        <p className="text-[12px] text-subtle">Ayrıntılı aşama, kaynak ve rol tabloları için İçgörüler &gt; Huni sekmesine bak.</p>
      </div>

      <div className="flex items-center gap-3">
        <Button variant="primary" disabled={busy} onClick={save}>
          {busy ? "Kaydediliyor…" : "Kaydet"}
        </Button>
        {msg && <span className={msgError ? "selectable text-[12px] text-risk" : "text-[12px] text-muted"}>{msg}</span>}
      </div>
    </div>
  );
}
