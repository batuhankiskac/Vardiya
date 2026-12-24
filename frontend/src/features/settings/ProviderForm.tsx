import { useState } from "react";
import { CheckCircle2, KeyRound, Loader2, Plug, Trash2, XCircle } from "lucide-react";
import { SettingsService, llm, model, type ProviderView } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { errText } from "../../lib/errors";
import { fmtDecimal, useT } from "../../i18n";

interface Props {
  /** Existing provider, or null when adding from a preset. */
  provider: ProviderView | null;
  preset: llm.Preset | null;
  notice: string;
  /** test is set when the save was part of a connection test. */
  onSaved: (id: string, test?: ProviderTest) => void;
  /** Result of a test that was started before this form was mounted for the saved provider. */
  initialTest?: ProviderTest;
  onDeleted: () => void;
  onCancel: () => void;
}

function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1 block text-[12px] font-semibold text-muted">{label}</span>
      {children}
      {hint && <span className="mt-0.5 block text-[12px] text-subtle">{hint}</span>}
    </label>
  );
}

export type ProviderTest = { ok: boolean; message: string; ms: number };

/** Add / edit form of one provider. API keys go straight to the OS keychain. */
export function ProviderForm({ provider, preset, notice, onSaved, onDeleted, onCancel, initialTest }: Props) {
  const t = useT();
  const isNew = provider === null;
  const kind = provider?.kind ?? preset?.kind ?? "openai";
  const isCli = kind.startsWith("cli_");
  const isOpenAI = kind === "openai";
  const needsKey = provider?.needsKey ?? (!!preset?.needsKey || kind === "anthropic" || !preset);
  const [name, setName] = useState(provider?.name ?? preset?.name ?? "");
  const [baseUrl, setBaseUrl] = useState(provider?.baseUrl ?? preset?.baseUrl ?? "");
  const [modelName, setModelName] = useState(provider?.model ?? preset?.defaultModel ?? "");
  const [cliPath, setCliPath] = useState(provider?.cliPath ?? "");
  const [conc, setConc] = useState(String(provider?.maxConcurrency ?? 0));
  const [apiKey, setApiKey] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [test, setTest] = useState<ProviderTest | null>(initialTest ?? null);

  const save = async (): Promise<string | null> => {
    setError("");
    try {
      const cfg: model.ProviderConfig = {
        id: provider?.id ?? "",
        name,
        kind,
        preset: provider?.preset ?? preset?.id ?? "",
        baseUrl,
        model: modelName,
        cliPath,
        maxConcurrency: Math.round(Number(conc)) || 0,
      };
      const saved = await SettingsService.SaveProvider(cfg, apiKey);
      setApiKey("");
      return saved.id;
    } catch (e) {
      setError(errText(e));
      return null;
    }
  };

  const onSave = async () => {
    setBusy("save");
    const id = await save();
    setBusy("");
    if (id) onSaved(id);
  };

  const onTest = async () => {
    setBusy("test");
    setTest(null);
    const id = await save();
    if (id) {
      let result: ProviderTest;
      try {
        const r = await SettingsService.TestProvider(id, modelName);
        result = { ok: r.ok, message: r.message, ms: r.latencyMs };
      } catch (e) {
        result = { ok: false, message: errText(e), ms: 0 };
      }
      setTest(result);
      onSaved(id, result);
    }
    setBusy("");
  };

  const onDelete = async () => {
    if (!provider) return;
    setBusy("delete");
    try {
      await SettingsService.DeleteProvider(provider.id);
      onDeleted();
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy("");
    }
  };

  const clearKey = async () => {
    if (!provider) return;
    try {
      await SettingsService.ClearAPIKey(provider.id);
      onSaved(provider.id);
    } catch (e) {
      setError(errText(e));
    }
  };

  return (
    <div className="space-y-3 rounded-lg border border-grid bg-paper p-4">
      {isCli && (
        <div className="border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[12px] leading-relaxed">
          {notice}
          {kind === "cli_vibe" && <div className="mt-1 text-muted">{t("settings.provider.vibeNote")}</div>}
          {kind === "cli_opencode" && <div className="mt-1 text-muted">{t("settings.provider.opencodeNote")}</div>}
        </div>
      )}
      {preset?.note && <div className="text-[12px] text-muted">{preset.note}</div>}
      <div className="grid grid-cols-2 gap-3">
        <Field label={t("settings.provider.name")}>
          <Input value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label={t("settings.routes.model")} hint={isCli ? t("settings.provider.cliModelHint") : undefined}>
          <Input value={modelName} onChange={(e) => setModelName(e.target.value)} spellCheck={false} placeholder={t("settings.provider.modelPlaceholder")} />
        </Field>
        {isOpenAI && (
          <div className="col-span-2">
            <Field label={t("settings.provider.baseUrl")} hint={t("settings.provider.baseUrlHint")}>
              <Input value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} spellCheck={false} placeholder="https://…/v1" />
            </Field>
          </div>
        )}
        {kind === "anthropic" && (
          <div className="col-span-2">
            <Field label={t("settings.provider.baseUrlOptional")} hint={t("settings.provider.anthropicHint")}>
              <Input value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} spellCheck={false} />
            </Field>
          </div>
        )}
        {isCli && (
          <div className="col-span-2">
            <Field label={t("settings.provider.cliPath")} hint={t("settings.provider.cliPathHint")}>
              <Input value={cliPath} onChange={(e) => setCliPath(e.target.value)} spellCheck={false} />
            </Field>
          </div>
        )}
        {!isCli && (needsKey || provider?.hasKey) && (
          <div className="col-span-2">
            <Field
              label={t("settings.provider.apiKey")}
              hint={t("settings.provider.apiKeyHint")}
            >
              <div className="flex gap-2">
                <Input
                  type="password"
                  value={apiKey}
                  onChange={(e) => setApiKey(e.target.value)}
                  placeholder={provider?.hasKey ? t("settings.provider.keyStoredPlaceholder") : t("settings.provider.keyPastePlaceholder")}
                  autoComplete="off"
                  spellCheck={false}
                />
                {provider?.hasKey && (
                  <Button variant="outline" onClick={clearKey} title={t("settings.provider.clearKeyTitle")}>
                    <KeyRound size={13} />
                    {t("common.delete")}
                  </Button>
                )}
              </div>
            </Field>
          </div>
        )}
        <Field label={t("settings.provider.concurrency")} hint={t("settings.provider.concurrencyHint")}>
          <Input type="number" min={0} max={16} value={conc} onChange={(e) => setConc(e.target.value)} />
        </Field>
      </div>

      {error && <div className="text-[13px] text-risk">{error}</div>}
      {test && (
        <div className={`flex items-start gap-1.5 text-[12px] ${test.ok ? "text-success" : "text-danger"}`}>
          {test.ok ? <CheckCircle2 size={14} className="mt-0.5 shrink-0" /> : <XCircle size={14} className="mt-0.5 shrink-0" />}
          <span className="selectable">
            {test.message} <span className="text-subtle">({t("common.time.seconds", { n: fmtDecimal(test.ms / 1000) })})</span>
          </span>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <Button variant="primary" disabled={!!busy} onClick={onSave}>
          {busy === "save" && <Loader2 size={13} className="animate-spin" />}
          {t("common.save")}
        </Button>
        <Button variant="outline" disabled={!!busy} onClick={onTest}>
          {busy === "test" ? <Loader2 size={13} className="animate-spin" /> : <Plug size={13} />}
          {t("settings.provider.test")}
        </Button>
        <Button variant="ghost" onClick={onCancel}>
          {isNew ? t("common.cancel") : t("common.close")}
        </Button>
        {!isNew && (
          <Button variant="danger" className="ml-auto" disabled={!!busy} onClick={onDelete}>
            <Trash2 size={13} />
            {t("settings.provider.delete")}
          </Button>
        )}
      </div>
    </div>
  );
}
