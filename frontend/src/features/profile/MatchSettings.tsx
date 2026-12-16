import { useEffect, useState } from "react";
import { MatchService, SettingsService, matchModels, type ProviderView } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { Field } from "./fields";

type Settings = matchModels.Settings;

/** Matching knobs: threshold, rerank budget, which provider class scores, embeddings. */
export function MatchSettings() {
  const [s, setS] = useState<Settings | null>(null);
  const [providers, setProviders] = useState<ProviderView[]>([]);
  const [msg, setMsg] = useState("");

  useEffect(() => {
    MatchService.GetSettings().then(setS).catch((e) => setMsg(errText(e)));
    SettingsService.Snapshot()
      .then((snap) => setProviders((snap.providers ?? []).filter((p) => p.kind === "openai")))
      .catch(() => {});
  }, []);
  if (!s) return <div className="text-[12px] text-muted">{msg || "Yükleniyor…"}</div>;

  const num = (v: string, fallback: number) => (v === "" || Number.isNaN(Number(v)) ? fallback : Number(v));
  const save = () =>
    MatchService.SaveSettings(s).then(
      () => setMsg("Kaydedildi"),
      (e) => setMsg(errText(e)),
    );

  return (
    <div className="max-w-[560px] space-y-4">
      <h2 className="text-[13px] font-semibold">Eşleştirme ayarları</h2>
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
      <div className="space-y-2 rounded-lg border border-border bg-elevated p-3">
        <div className="text-[12.5px] font-medium">Ön eleme (yerel ve ücretsiz)</div>
        <p className="text-[11.5px] text-muted">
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
      <div className="flex items-center gap-3">
        <Button variant="primary" onClick={save}>
          Kaydet
        </Button>
        {msg && <span className="text-[12px] text-muted">{msg}</span>}
      </div>
    </div>
  );
}
