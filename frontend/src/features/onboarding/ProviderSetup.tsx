import { useCallback, useEffect, useRef, useState } from "react";
import { Loader2 } from "lucide-react";
import { SettingsService, type ProviderView, type SettingsSnapshot } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Select } from "../../components/ui/select";
import { errText } from "../../lib/errors";
import { ProviderForm } from "../settings/ProviderForm";
import { useT } from "../../i18n";

const emptySnap: SettingsSnapshot = {
  providers: [],
  presets: [],
  clis: [],
  bulk: { providerId: "", model: "" },
  quality: { providerId: "", model: "" },
  subscriptionNotice: "",
};

/** Provider setup: subscription CLIs first, else an API key form. Routes both bulk and quality tasks to the choice. */
export function ProviderSetup({ onChanged }: { onChanged: (ok: boolean) => void }) {
  const t = useT();
  const [snap, setSnap] = useState<SettingsSnapshot>(emptySnap);
  const [adding, setAdding] = useState("");
  const [busy, setBusy] = useState("");
  const [note, setNote] = useState("");
  // Providers added in this setup by preset: another try edits the same one.
  const added = useRef<Record<string, string>>({});

  const load = useCallback(
    () =>
      SettingsService.Snapshot()
        .then((s) => {
          setSnap({ ...s, providers: s.providers ?? [], presets: s.presets ?? [], clis: s.clis ?? [] });
          return s;
        })
        .catch((e) => {
          setNote(errText(e));
          return emptySnap;
        }),
    [],
  );
  useEffect(() => {
    load();
  }, [load]);

  const route = async (id: string, modelName: string) => {
    await SettingsService.SetRoute("bulk", id, modelName);
    await SettingsService.SetRoute("quality", id, modelName);
    await load();
  };

  const useCli = async (preset: string) => {
    setBusy(preset);
    setNote("");
    try {
      let p: ProviderView | undefined = (await load()).providers?.find((x) => x.preset === preset);
      if (!p) {
        const pr = (snap.presets ?? []).find((x) => x.id === preset);
        if (!pr) throw new Error(t("onboarding.provider.notFound"));
        const saved = await SettingsService.SaveProvider({ id: "", name: pr.name, kind: pr.kind, preset: pr.id, baseUrl: "", model: pr.defaultModel, cliPath: "", maxConcurrency: 0 }, "");
        p = (await load()).providers?.find((x) => x.id === saved.id);
      }
      if (!p) throw new Error(t("onboarding.provider.addFailed"));
      await route(p.id, p.model);
      // The panel closes only after a good test, so that a failure stays readable.
      const r = await SettingsService.TestProvider(p.id, p.model).catch((e) => ({ ok: false, message: errText(e) }));
      setNote(r.ok ? t("onboarding.provider.ready", { name: p.name, message: r.message }) : t("onboarding.provider.testFailed", { name: p.name, message: r.message }));
      onChanged(r.ok);
    } catch (e) {
      setNote(errText(e));
    } finally {
      setBusy("");
    }
  };

  const addPreset = (snap.presets ?? []).find((p) => p.id === adding);
  const cliPresets = (snap.clis ?? []).filter((c) => c.found);

  return (
    <div className="border border-grid bg-paper px-4 py-3" style={{ borderRadius: 6 }}>
      {cliPresets.length > 0 && (
        <div className="mb-3">
          <div className="mb-1 text-[13px] font-semibold">{t("onboarding.provider.useSubscription")}</div>
          {cliPresets.map((c) => (
            <div key={c.binary} className="flex items-center gap-3 border-t border-grid py-2 first:border-0">
              <span className="w-[120px] text-[13px] font-semibold">{c.name}</span>
              <Badge tone="success">{t("settings.providers.installed")}</Badge>
              <span className="min-w-0 flex-1 truncate text-[12px] text-subtle" title={c.path}>
                {c.path}
              </span>
              <Button size="sm" variant="primary" disabled={busy !== ""} onClick={() => useCli(c.preset)}>
                {busy === c.preset ? <Loader2 size={12} className="animate-spin" /> : null}
                {t("onboarding.provider.useThis")}
              </Button>
            </div>
          ))}
          {snap.subscriptionNotice && <p className="mt-1 text-[12px] leading-relaxed text-muted">{snap.subscriptionNotice}</p>}
        </div>
      )}
      <div className="text-[13px] font-semibold">{cliPresets.length > 0 ? t("onboarding.provider.orAddKey") : t("onboarding.provider.addKey")}</div>
      <p className="mb-2 text-[12px] text-muted">{t("onboarding.provider.keyNote")}</p>
      <Select
        aria-label={t("settings.providers.pickKind")}
        className="w-[280px]"
        value={adding}
        onValueChange={setAdding}
        options={[{ value: "", label: t("settings.providers.pickKind") }, ...(snap.presets ?? []).filter((p) => !p.id.startsWith("cli_")).map((p) => ({ value: p.id, label: p.name }))]}
      />
      {addPreset && (
        <div className="mt-3">
          <ProviderForm
            key={addPreset.id}
            provider={snap.providers?.find((p) => p.id === added.current[addPreset.id]) ?? null}
            preset={addPreset}
            notice={snap.subscriptionNotice}
            onSaved={async (id, test) => {
              added.current[addPreset.id] = id;
              const s = await load();
              const p = s.providers?.find((x) => x.id === id);
              setAdding((cur) => (cur === addPreset.id ? "" : cur)); // not the form opened during the test
              if (!p) return;
              try {
                await route(p.id, p.model);
              } catch (e) {
                setNote(errText(e));
                return;
              }
              if (test) setNote(t(test.ok ? "onboarding.provider.ready" : "onboarding.provider.testFailed", { name: p.name, message: test.message }));
              onChanged(test?.ok ?? true);
            }}
            onDeleted={() => load().then(() => setAdding(""))}
            onCancel={() => setAdding("")}
          />
        </div>
      )}
      {note && <div className="mt-2 text-[13px] text-muted">{note}</div>}
    </div>
  );
}
