import { useCallback, useEffect, useState } from "react";
import { AutoExtractSetting } from "./AutoExtractSetting";
import { Plus } from "lucide-react";
import { SettingsService, llm, model, type ProviderView, type SettingsSnapshot } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Select } from "../../components/ui/select";
import { dragStyle, headerClass } from "../../lib/platform";
import { errText } from "../../lib/errors";
import { cn } from "../../lib/cn";
import { ProviderForm } from "./ProviderForm";
import { TypstSection } from "./TypstSection";
import { DataSection } from "./DataSection";
import { AutopilotSection } from "./AutopilotSection";
import { RemindersSection } from "./RemindersSection";
import { UpdateSection } from "./UpdateSection";

const customPreset: llm.Preset = {
  id: "",
  name: "Özel sağlayıcı",
  kind: llm.Kind.KindOpenAI,
  baseUrl: "",
  defaultModel: "",
  structMode: "schema",
  needsKey: true,
  local: false,
  concurrency: 4,
  note: "Herhangi bir OpenAI uyumlu uç nokta (taban adresi /v1 ile biten).",
};

const emptySnap: SettingsSnapshot = {
  providers: [],
  presets: [],
  clis: [],
  bulk: { providerId: "", model: "" },
  quality: { providerId: "", model: "" },
  subscriptionNotice: "",
};

function kindBadge(p: ProviderView) {
  if (p.isCli) return <Badge tone="neutral">Abonelik</Badge>;
  if (!p.needsKey) return <Badge tone="outline">Yerel</Badge>;
  return <Badge tone="accent">API</Badge>;
}

function Section({ title, hint, children }: { title: string; hint?: string; children: React.ReactNode }) {
  return (
    <section className="mt-6">
      <h2 className="text-[18px] font-bold">{title}</h2>
      {hint && <p className="mt-0.5 mb-2 text-[12px] text-muted">{hint}</p>}
      {!hint && <div className="mb-2" />}
      {children}
    </section>
  );
}

interface RouteRowProps {
  title: string;
  hint: string;
  value: llm.Route;
  providers: ProviderView[];
  onSave: (providerId: string, modelName: string) => Promise<void>;
}

function RouteRow({ title, hint, value, providers, onSave }: RouteRowProps) {
  const [providerId, setProviderId] = useState(value.providerId);
  const [modelName, setModelName] = useState(value.model);
  const [saved, setSaved] = useState("");
  useEffect(() => {
    setProviderId(value.providerId);
    setModelName(value.model);
  }, [value.providerId, value.model]);

  const dirty = providerId !== value.providerId || modelName !== value.model;
  return (
    <div className="grid grid-cols-[1fr_210px_210px_auto] items-center gap-3 border-b border-grid py-2.5 last:border-0">
      <div>
        <div className="text-[13px] font-semibold">{title}</div>
        <div className="text-[12px] text-subtle">{hint}</div>
      </div>
      <Select
        value={providerId}
        onValueChange={(id) => {
          setProviderId(id);
          setModelName(providers.find((p) => p.id === id)?.model ?? "");
        }}
        options={[{ value: "", label: "Seçilmedi" }, ...providers.map((p) => ({ value: p.id, label: p.name }))]}
      />
      <Input value={modelName} onChange={(e) => setModelName(e.target.value)} placeholder="Model" spellCheck={false} />
      <Button
        variant={dirty ? "primary" : "outline"}
        disabled={!providerId || !dirty}
        onClick={() => onSave(providerId, modelName).then(() => setSaved("Kaydedildi"), (e) => setSaved(errText(e)))}
      >
        {saved && !dirty ? saved : "Uygula"}
      </Button>
    </div>
  );
}

export function SettingsPage() {
  const [snap, setSnap] = useState<SettingsSnapshot>(emptySnap);
  const [usage, setUsage] = useState<model.UsageSummary[]>([]);
  const [editing, setEditing] = useState<string | null>(null); // provider id, or "new:<preset>"
  const [pickPreset, setPickPreset] = useState("");
  const [error, setError] = useState("");

  const load = useCallback(() => {
    SettingsService.Snapshot()
      .then((s) => {
        setSnap({ ...s, providers: s.providers ?? [], presets: s.presets ?? [], clis: s.clis ?? [] });
        setError("");
      })
      .catch((e) => setError(errText(e)));
    SettingsService.Usage()
      .then((u) => setUsage(u ?? []))
      .catch(() => {});
  }, []);
  useEffect(load, [load]);

  const providers = snap.providers ?? [];
  const presets = snap.presets ?? [];
  const editingProvider = editing && !editing.startsWith("new:") ? (providers.find((p) => p.id === editing) ?? null) : null;
  const newPreset =
    editing === "new:custom" ? customPreset : editing?.startsWith("new:") ? (presets.find((p) => p.id === editing.slice(4)) ?? null) : null;
  const providerName = (id: string) => providers.find((p) => p.id === id)?.name ?? id;

  const totalCost = usage.reduce((n, u) => n + (u.costKnown ? u.costUsd : 0), 0);

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center border-b border-grid px-6", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">Ayarlar</h1>
      </div>
      <ScrollArea className="flex-1">
        <div className="max-w-[860px] px-6 pb-12">
          {error && <div className="mt-3 text-[13px] text-risk selectable">Ayarlar yüklenemedi: {error}</div>}

          <Section
            title="Görev yönlendirme"
            hint="Her iş türü için hangi sağlayıcının ve modelin kullanılacağını seç. Toplu işler çok sayıda ve ucuz olmalı; kaliteli işler az ve önemlidir."
          >
            <div className="border-y border-grid">
              <RouteRow
                title="Toplu işler"
                hint="İlan ayrıştırma, ön eleme"
                value={snap.bulk}
                providers={providers}
                onSave={(id, m) => SettingsService.SetRoute("bulk", id, m).then(load)}
              />
              <RouteRow
                title="Kaliteli işler"
                hint="CV ve kapak mektubu (sonraki sürümler)"
                value={snap.quality}
                providers={providers}
                onSave={(id, m) => SettingsService.SetRoute("quality", id, m).then(load)}
              />
            </div>
          </Section>

          <Section title="Uygulama">
            <AutoExtractSetting />
          </Section>

          <Section title="Hatırlatmalar" hint="Mülakat, son başvuru ve takip hatırlatmaları masaüstü bildirimi olarak gelir. Uygulama açıkken (ya da tepside çalışırken) işler.">
            <RemindersSection />
          </Section>

          <Section title="Güncellemeler">
            <UpdateSection />
          </Section>

          <Section title="Otomatik pilot" hint="Yeni ilanları günlük bütçe içinde eleyip puanlar ve uygun olanları bildirir.">
            <AutopilotSection />
          </Section>

          <Section title="Sağlayıcılar">
            <div className="mb-3 border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[12px] leading-relaxed">
              <span className="font-semibold">Abonelik sağlayıcıları (Claude Code, Mistral Vibe, OpenCode):</span> {snap.subscriptionNotice}
            </div>
            <div className="border-y border-grid">
              {providers.length === 0 && <div className="px-2 py-3 text-[13px] text-muted">Henüz sağlayıcı yok. Aşağıdan bir tür seçip ekle.</div>}
              {providers.map((p) => (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => setEditing(editing === p.id ? null : p.id)}
                  className={cn(
                    "flex w-full items-center gap-3 border-b border-grid px-2 py-2 text-left last:border-0 cursor-default hover:bg-hover",
                    editing === p.id && "bg-selected",
                  )}
                >
                  <span className="min-w-[170px] text-[13px] font-semibold">{p.name}</span>
                  {kindBadge(p)}
                  <span className="min-w-0 flex-1 truncate text-[12px] text-muted">{p.model || "model seçilmedi"}</span>
                  {p.isCli ? (
                    p.installed ? <Badge tone="success">Kurulu</Badge> : <Badge tone="danger">Bulunamadı</Badge>
                  ) : p.needsKey ? (
                    p.hasKey ? <Badge tone="success">Anahtar kayıtlı</Badge> : <Badge tone="warning">Anahtar yok</Badge>
                  ) : null}
                </button>
              ))}
            </div>

            {editingProvider && (
              <div className="mt-3">
                <ProviderForm
                  key={editingProvider.id}
                  provider={editingProvider}
                  preset={null}
                  notice={snap.subscriptionNotice}
                  onSaved={() => load()}
                  onDeleted={() => {
                    setEditing(null);
                    load();
                  }}
                  onCancel={() => setEditing(null)}
                />
              </div>
            )}
            {newPreset && (
              <div className="mt-3">
                <ProviderForm
                  key={newPreset.id}
                  provider={null}
                  preset={newPreset}
                  notice={snap.subscriptionNotice}
                  onSaved={(id) => {
                    setEditing(id);
                    load();
                  }}
                  onDeleted={() => setEditing(null)}
                  onCancel={() => setEditing(null)}
                />
              </div>
            )}

            <div className="mt-3 flex items-center gap-2">
              <Select
                className="w-[260px]"
                value={pickPreset}
                onValueChange={setPickPreset}
                options={[
                  { value: "", label: "Sağlayıcı türü seç…" },
                  ...presets.map((p) => ({ value: p.id, label: p.name })),
                  { value: "custom", label: "Özel (OpenAI uyumlu adres)" },
                ]}
              />
              <Button
                variant="outline"
                disabled={!pickPreset}
                onClick={() => {
                  if (pickPreset === "custom") {
                    setEditing("new:custom");
                  } else {
                    setEditing("new:" + pickPreset);
                  }
                  setPickPreset("");
                }}
              >
                <Plus size={13} />
                Ekle
              </Button>
            </div>
          </Section>

          <Section title="Algılanan CLI araçları" hint="Bu makinede kurulu komut satırı ajanları. Kurulu olanlar sağlayıcı listesine otomatik eklenir.">
            <div className="border-y border-grid">
              {(snap.clis ?? []).map((c) => (
                <div key={c.binary} className="flex items-center gap-3 border-b border-grid px-2 py-2 last:border-0">
                  <span className="w-[120px] text-[13px] font-semibold">{c.name}</span>
                  {c.found ? <Badge tone="success">Kurulu</Badge> : <Badge tone="outline">{c.optional ? "Kurulu değil (isteğe bağlı)" : "Bulunamadı"}</Badge>}
                  <span className="min-w-0 flex-1 truncate text-[12px] text-subtle" title={c.path || c.unchecked}>
                    {c.found ? c.path : ""}
                    {c.unchecked && <span className="ml-2 text-warning">{c.unchecked}</span>}
                  </span>
                </div>
              ))}
            </div>
          </Section>

          <Section title="Başvuru paketi" hint="CV'yi PDF'e çeviren Typst aracı ve doğrulama ayarı. Typst yoksa: macOS'ta brew install typst, Windows'ta winget install --id Typst.Typst.">
            <TypstSection />
          </Section>

          <Section title="Kullanım" hint="Çağrı, token ve tahmini maliyet. Fiyatlar yaklaşıktır; abonelik sağlayıcılarında maliyet yerine plan kotası harcanır.">
            {usage.length === 0 ? (
              <div className="border-y border-grid py-3 text-[13px] text-muted">Henüz çağrı yapılmadı.</div>
            ) : (
              <div className="border-y border-grid">
                <table className="w-full border-collapse text-[13px]">
                  <thead>
                    <tr className="text-left text-[12px] font-semibold text-muted">
                      <th className="px-2 py-2 font-semibold">Sağlayıcı</th>
                      <th className="px-2 py-2 font-semibold">Model</th>
                      <th className="px-2 py-2 text-right font-semibold">Çağrı</th>
                      <th className="px-2 py-2 text-right font-semibold">Önbellek</th>
                      <th className="px-2 py-2 text-right font-semibold">Hata</th>
                      <th className="px-2 py-2 text-right font-semibold">Token (gir/çık)</th>
                      <th className="px-2 py-2 text-right font-semibold">Tahmini maliyet</th>
                    </tr>
                  </thead>
                  <tbody>
                    {usage.map((u) => (
                      <tr key={u.providerId + u.model} className="border-t border-grid">
                        <td className="px-2 py-1.5">{providerName(u.providerId)}</td>
                        <td className="px-2 py-1.5 text-muted">{u.model}</td>
                        <td className="px-2 py-1.5 text-right">{u.calls}</td>
                        <td className="px-2 py-1.5 text-right text-muted">{u.cacheHits}</td>
                        <td className={cn("px-2 py-1.5 text-right", u.errors > 0 ? "text-danger" : "text-muted")}>{u.errors}</td>
                        <td className="px-2 py-1.5 text-right text-muted">
                          {u.tokensIn.toLocaleString("tr-TR")} / {u.tokensOut.toLocaleString("tr-TR")}
                        </td>
                        <td className="px-2 py-1.5 text-right">
                          {u.costKnown ? `$${u.costUsd.toFixed(4)}` : <span className="text-subtle">abonelik / bilinmiyor</span>}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                  <tfoot>
                    <tr className="border-t border-border text-[12px]">
                      <td className="px-2 py-1.5 font-semibold" colSpan={6}>
                        Toplam (bilinen fiyatlı)
                      </td>
                      <td className="px-2 py-1.5 text-right font-semibold">${totalCost.toFixed(4)}</td>
                    </tr>
                  </tfoot>
                </table>
              </div>
            )}
          </Section>

          <DataSection />
        </div>
      </ScrollArea>
    </div>
  );
}
