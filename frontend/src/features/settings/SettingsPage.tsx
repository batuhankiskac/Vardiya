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
import { ProviderForm, type ProviderTest } from "./ProviderForm";
import { TypstSection } from "./TypstSection";
import { ExtensionSection } from "./ExtensionSection";
import { DataSection } from "./DataSection";
import { AutopilotSection } from "./AutopilotSection";
import { RemindersSection } from "./RemindersSection";
import { UpdateSection } from "./UpdateSection";
import { LanguageSetting } from "./LanguageSetting";
import { fmtCurrency, fmtNumber, t, useLocale, useT, tDynamic, whenLocaleSaved } from "../../i18n";

// A function so name/note follow the UI language.
const customPreset = (): llm.Preset => ({
  id: "",
  name: t("settings.providers.customName"),
  kind: llm.Kind.KindOpenAI,
  baseUrl: "",
  defaultModel: "",
  structMode: "schema",
  needsKey: true,
  local: false,
  concurrency: 4,
  note: t("settings.providers.customNote"),
});

const emptySnap: SettingsSnapshot = {
  providers: [],
  presets: [],
  clis: [],
  bulk: { providerId: "", model: "" },
  quality: { providerId: "", model: "" },
  subscriptionNotice: "",
};

function kindBadge(p: ProviderView) {
  if (p.isCli) return <Badge tone="neutral">{t("settings.providers.kindSubscription")}</Badge>;
  if (!p.needsKey) return <Badge tone="outline">{t("settings.providers.kindLocal")}</Badge>;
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
  const t = useT();
  const [providerId, setProviderId] = useState(value.providerId);
  const [modelName, setModelName] = useState(value.model);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState("");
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
        {error && <div className="text-[12px] text-danger">{error}</div>}
      </div>
      <Select
        aria-label={`${title}: ${t("settings.routes.provider")}`}
        value={providerId}
        onValueChange={(id) => {
          setError("");
          setProviderId(id);
          setModelName(providers.find((p) => p.id === id)?.model ?? "");
        }}
        options={[{ value: "", label: t("settings.routes.none") }, ...providers.map((p) => ({ value: p.id, label: p.name }))]}
      />
      <Input aria-label={`${title}: ${t("settings.routes.model")}`} value={modelName} onChange={(e) => { setError(""); setModelName(e.target.value); }} placeholder={t("settings.routes.model")} spellCheck={false} />
      <Button
        variant={dirty ? "primary" : "outline"}
        disabled={!dirty}
        onClick={() => {
          setError("");
          onSave(providerId, modelName).then(() => setSaved(true), (e) => setError(errText(e)));
        }}
      >
        {saved && !dirty && providerId ? t("common.saved") : t("common.apply")}
      </Button>
    </div>
  );
}

const usd = (v: number) => fmtCurrency(v, "USD", { minimumFractionDigits: 4, maximumFractionDigits: 4 });

export function SettingsPage({ active }: { active: boolean }) {
  const t = useT();
  const locale = useLocale();
  const [snap, setSnap] = useState<SettingsSnapshot>(emptySnap);
  const [usage, setUsage] = useState<model.UsageSummary[]>([]);
  const [editing, setEditing] = useState<string | null>(null); // provider id, or "new:<preset>"
  const [firstTest, setFirstTest] = useState<{ id: string; result: ProviderTest } | null>(null);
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
  // Preset names and notes are rendered by Go in the stored UI language: reload after a switch is saved.
  useEffect(() => {
    whenLocaleSaved().then(load);
  }, [load, locale]);
  // Usage grows while the app works.
  useEffect(() => {
    if (active) SettingsService.Usage().then((u) => setUsage(u ?? [])).catch(() => {});
  }, [active]);

  const providers = snap.providers ?? [];
  const presets = snap.presets ?? [];
  const editingProvider = editing && !editing.startsWith("new:") ? (providers.find((p) => p.id === editing) ?? null) : null;
  const newPreset =
    editing === "new:custom" ? customPreset() : editing?.startsWith("new:") ? (presets.find((p) => p.id === editing.slice(4)) ?? null) : null;
  const providerName = (id: string) => providers.find((p) => p.id === id)?.name ?? t("settings.usage.deletedProvider");

  const totalCost = usage.reduce((n, u) => n + (u.costKnown ? u.costUsd : 0), 0);

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center border-b border-grid px-6", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">{t("settings.title")}</h1>
      </div>
      <ScrollArea className="flex-1">
        <div className="max-w-[860px] px-6 pb-12">
          {error && <div className="mt-3 text-[13px] text-risk selectable">{t("settings.loadError", { error })}</div>}

          {/* Bilingual on purpose: findable whichever language is active. */}
          <Section title="Dil / Language" hint={t("settings.language.hint")}>
            <LanguageSetting />
          </Section>

          <Section title={t("settings.routes.title")} hint={t("settings.routes.hint")}>
            <div className="border-y border-grid">
              <RouteRow
                title={t("settings.routes.bulk")}
                hint={t("settings.routes.bulkHint")}
                value={snap.bulk}
                providers={providers}
                onSave={(id, m) => SettingsService.SetRoute("bulk", id, m).then(load)}
              />
              <RouteRow
                title={t("settings.routes.quality")}
                hint={t("settings.routes.qualityHint")}
                value={snap.quality}
                providers={providers}
                onSave={(id, m) => SettingsService.SetRoute("quality", id, m).then(load)}
              />
            </div>
          </Section>

          <Section title={t("settings.app.title")}>
            <AutoExtractSetting />
          </Section>

          <Section title={t("settings.reminders.title")} hint={t("settings.reminders.hint")}>
            <RemindersSection />
          </Section>

          <Section title={t("settings.update.title")}>
            <UpdateSection active={active} />
          </Section>

          <Section title={t("settings.autopilot.title")} hint={t("settings.autopilot.hint")}>
            <AutopilotSection active={active} />
          </Section>

          <Section title={t("settings.extension.title")} hint={t("settings.extension.hint")}>
            <ExtensionSection />
          </Section>

          <Section title={t("settings.providers.title")}>
            <div className="mb-3 border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[12px] leading-relaxed">
              <span className="font-semibold">{t("settings.providers.subscriptionLead")}</span> {snap.subscriptionNotice}
            </div>
            <div className="border-y border-grid">
              {providers.length === 0 && <div className="px-2 py-3 text-[13px] text-muted">{t("settings.providers.empty")}</div>}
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
                  <span className="min-w-0 flex-1 truncate text-[12px] text-muted">{p.model || t("settings.providers.noModel")}</span>
                  {p.isCli ? (
                    p.installed ? <Badge tone="success">{t("settings.providers.installed")}</Badge> : <Badge tone="danger">{t("settings.providers.notFound")}</Badge>
                  ) : p.needsKey ? (
                    p.hasKey ? <Badge tone="success">{t("settings.providers.keyStored")}</Badge> : <Badge tone="warning">{t("settings.providers.noKey")}</Badge>
                  ) : null}
                </button>
              ))}
            </div>

            {editingProvider && (
              <div className="mt-3">
                <ProviderForm
                  key={editingProvider.id}
                  provider={editingProvider}
                  initialTest={firstTest?.id === editingProvider.id ? firstTest.result : undefined}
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
                  onSaved={(id, result) => {
                    setFirstTest(result ? { id, result } : null);
                    // The user may have opened another form while the test ran.
                    setEditing((cur) => (cur === editing ? id : cur));
                    load();
                  }}
                  onDeleted={() => setEditing(null)}
                  onCancel={() => setEditing(null)}
                />
              </div>
            )}

            <div className="mt-3 flex items-center gap-2">
              <Select
                aria-label={t("settings.providers.pickKind")}
                className="w-[260px]"
                value={pickPreset}
                onValueChange={setPickPreset}
                options={[
                  { value: "", label: t("settings.providers.pickKind") },
                  // Grouped by Preset.group; subscription CLIs that are not
                  // installed on this machine are hidden (they cannot work).
                  ...presets
                    .filter((p) => p.group !== "subscription" || !p.id.startsWith("cli_") || (snap.clis ?? []).some((c) => c.preset === p.id && c.found))
                    .map((p) => ({ value: p.id, label: p.name, group: tDynamic(`settings.providers.groups.${p.group || "api"}`, undefined, p.group) })),
                  { value: "custom", label: t("settings.providers.customOption"), group: t("settings.providers.groups.api") },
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
                {t("common.add")}
              </Button>
            </div>
          </Section>

          <Section title={t("settings.clis.title")} hint={t("settings.clis.hint")}>
            <div className="border-y border-grid">
              {(snap.clis ?? []).map((c) => (
                <div key={c.binary} className="flex items-center gap-3 border-b border-grid px-2 py-2 last:border-0">
                  <span className="w-[120px] text-[13px] font-semibold">{c.name}</span>
                  {c.found ? <Badge tone="success">{t("settings.providers.installed")}</Badge> : <Badge tone="outline">{c.optional ? t("settings.clis.optionalMissing") : t("settings.providers.notFound")}</Badge>}
                  <span className="min-w-0 flex-1 truncate text-[12px] text-subtle" title={c.path || c.unchecked}>
                    {c.found ? c.path : ""}
                    {c.unchecked && <span className="ml-2 text-warning">{c.unchecked}</span>}
                  </span>
                </div>
              ))}
            </div>
          </Section>

          <Section title={t("settings.typst.title")} hint={t("settings.typst.hint")}>
            <TypstSection />
          </Section>

          <Section title={t("settings.usage.title")} hint={t("settings.usage.hint")}>
            {usage.length === 0 ? (
              <div className="border-y border-grid py-3 text-[13px] text-muted">{t("settings.usage.empty")}</div>
            ) : (
              <div className="border-y border-grid">
                <table className="w-full border-collapse text-[13px]">
                  <thead>
                    <tr className="text-left text-[12px] font-semibold text-muted">
                      <th className="px-2 py-2 font-semibold">{t("settings.usage.provider")}</th>
                      <th className="px-2 py-2 font-semibold">{t("settings.routes.model")}</th>
                      <th className="px-2 py-2 text-right font-semibold">{t("settings.usage.calls")}</th>
                      <th className="px-2 py-2 text-right font-semibold">{t("settings.usage.cache")}</th>
                      <th className="px-2 py-2 text-right font-semibold">{t("settings.usage.errors")}</th>
                      <th className="px-2 py-2 text-right font-semibold">{t("settings.usage.tokens")}</th>
                      <th className="px-2 py-2 text-right font-semibold">{t("settings.usage.cost")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {usage.map((u) => (
                      <tr key={u.providerId + u.model} className="border-t border-grid">
                        <td className="px-2 py-1.5">{providerName(u.providerId)}</td>
                        <td className="px-2 py-1.5 text-muted">{u.model}</td>
                        <td className="px-2 py-1.5 text-right">{fmtNumber(u.calls)}</td>
                        <td className="px-2 py-1.5 text-right text-muted">{fmtNumber(u.cacheHits)}</td>
                        <td className={cn("px-2 py-1.5 text-right", u.errors > 0 ? "text-danger" : "text-muted")}>{fmtNumber(u.errors)}</td>
                        <td className="px-2 py-1.5 text-right text-muted">
                          {fmtNumber(u.tokensIn)} / {fmtNumber(u.tokensOut)}
                        </td>
                        <td className="px-2 py-1.5 text-right">
                          {u.costKnown ? usd(u.costUsd) : <span className="text-subtle">{t("settings.usage.costUnknown")}</span>}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                  <tfoot>
                    <tr className="border-t border-border text-[12px]">
                      <td className="px-2 py-1.5 font-semibold" colSpan={6}>
                        {t("settings.usage.total")}
                      </td>
                      <td className="px-2 py-1.5 text-right font-semibold">{usd(totalCost)}</td>
                    </tr>
                  </tfoot>
                </table>
              </div>
            )}
          </Section>

          <DataSection active={active} />
        </div>
      </ScrollArea>
    </div>
  );
}
