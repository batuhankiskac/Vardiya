import { useCallback, useEffect, useRef, useState } from "react";
import { AutopilotService, autopilot } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { errText } from "../../lib/errors";
import { relativeTime } from "../../lib/format";
import { useQueue } from "../../lib/useQueue";
import { tRich, useLocale, useT, whenLocaleSaved } from "../../i18n";

function Num({ label, hint, value, min, max, onChange }: { label: string; hint: string; value: number; min: number; max: number; onChange: (n: number) => void }) {
  return (
    <div className="flex flex-wrap items-center gap-x-6 gap-y-1.5 border-b border-grid py-2.5 last:border-0">
      <div className="min-w-[220px] flex-1">
        <div className="text-[13px] font-semibold">{label}</div>
        <div className="text-[12px] text-subtle">{hint}</div>
      </div>
      <Input
        aria-label={label}
        type="number"
        className="w-[90px] shrink-0 text-right"
        min={min}
        max={max}
        value={value}
        onChange={(e) => onChange(Number.isNaN(e.target.valueAsNumber) ? 0 : Math.round(e.target.valueAsNumber))}
      />
    </div>
  );
}

/** Settings → Otomatik pilot: on/off, daily call caps, notification toggle and today's usage. */
export function AutopilotSection({ active }: { active: boolean }) {
  const t = useT();
  const locale = useLocale();
  const [s, setS] = useState<autopilot.Settings | null>(null);
  const [saved, setSaved] = useState<autopilot.Settings | null>(null);
  const stored = useRef<autopilot.Settings | null>(null); // as saved, but at once
  const queue = useQueue();
  const [status, setStatus] = useState<autopilot.Status | null>(null);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false); // stored; said until the next edit

  const load = useCallback(() => {
    Promise.all([AutopilotService.Settings(), AutopilotService.Status()])
      .then(([cfg, st]) => {
        setS(cfg);
        setSaved(cfg);
        stored.current = cfg;
        setStatus(st);
      })
      .catch((e) => setError(errText(e)));
  }, []);
  useEffect(load, [load]);
  useEffect(() => {
    // status.waiting is rendered by Go in the stored UI language.
    if (active) whenLocaleSaved().then(() => AutopilotService.Status()).then(setStatus).catch(() => {});
  }, [active, locale]);

  if (!s || !saved) return <div className="text-[12px] text-subtle">{error || t("common.loading")}</div>;
  const dirty = JSON.stringify({ ...s, enabledAt: "" }) !== JSON.stringify({ ...saved, enabledAt: "" });

  const numbers = (x: autopilot.Settings) => JSON.stringify({ ...x, enabled: false, enabledAt: "" });
  // The switch may still be on its way to the store: the form does not turn it back.
  const save = (next: autopilot.Settings) =>
    queue(() => AutopilotService.SaveSettings({ ...next, enabled: (stored.current ?? next).enabled }))
      .then((r) => {
        stored.current = r;
        setS((cur) => (cur && numbers(cur) !== numbers(next) ? { ...cur, enabled: r.enabled, enabledAt: r.enabledAt } : r));
        setSaved(r);
        setError("");
        setDone(true);
        return AutopilotService.Status().then(setStatus);
      })
      .catch((e) => {
        setDone(false);
        setError(errText(e));
      });

  // The switch stores nothing else: numbers being typed wait for "Save", and an
  // invalid one must not keep the autopilot running.
  const toggle = (enabled: boolean) =>
    queue(() => AutopilotService.SaveSettings({ ...(stored.current ?? saved), enabled }))
      .then((r) => {
        stored.current = r;
        setS((cur) => cur && { ...cur, enabled: r.enabled, enabledAt: r.enabledAt });
        setSaved(r);
        setError("");
        setDone(true);
        return AutopilotService.Status().then(setStatus);
      })
      .catch((e) => {
        setDone(false);
        setError(errText(e));
      });

  return (
    <div className="space-y-3">
      <div className="border-l-2 border-lacivert bg-accent-soft px-3 py-2 text-[12px] leading-relaxed">
        {tRich("settings.autopilot.explain", { new: <b>{t("settings.autopilot.newWord")}</b> })}
      </div>
      <label className="flex cursor-default items-start gap-2 border-y border-grid py-3 text-[13px]">
        <input type="checkbox" className="mt-0.5" checked={s.enabled} onChange={(e) => toggle(e.target.checked)} />
        <span>
          {t("settings.autopilot.title")}
          <span className="block text-[12px] text-muted">
            {s.enabled ? t("settings.autopilot.on") : t("settings.autopilot.off")} {t("settings.autopilot.onHint")}
            {s.enabled && s.enabledAt && ` ${t("settings.autopilot.since", { when: relativeTime(s.enabledAt) })}`}
          </span>
        </span>
      </label>
      <div className="border-y border-grid">
        <Num label={t("settings.autopilot.extractCap")} hint={t("settings.autopilot.extractCapHint")} value={s.maxExtractPerDay} min={0} max={1000} onChange={(n) => setS({ ...s, maxExtractPerDay: n })} />
        <Num label={t("settings.autopilot.rerankCap")} hint={t("settings.autopilot.rerankCapHint")} value={s.maxRerankPerDay} min={0} max={1000} onChange={(n) => setS({ ...s, maxRerankPerDay: n })} />
        <Num label={t("settings.autopilot.topK")} hint={t("settings.autopilot.topKHint")} value={s.rerankTopK} min={1} max={100} onChange={(n) => setS({ ...s, rerankTopK: n })} />
        <label className="flex cursor-default items-center gap-2 py-2.5 text-[13px]">
          <input type="checkbox" checked={s.notify} onChange={(e) => setS({ ...s, notify: e.target.checked })} />
          <span>
            {t("settings.autopilot.notify")}
            <span className="block text-[12px] text-subtle">{t("settings.autopilot.notifyHint", { threshold: status?.threshold ?? 60 })}</span>
          </span>
        </label>
      </div>
      {status && (
        <div className="text-[12px] text-muted">
          <span className="mr-4">{t("settings.autopilot.todayExtract", { used: status.extract.used, cap: status.extract.cap })}</span>
          <span>{t("settings.autopilot.todayRerank", { used: status.rerank.used, cap: status.rerank.cap })}</span>
          {status.waiting && <span className="ml-2 text-warning">{status.waiting}</span>}
        </div>
      )}
      <div className="flex items-center gap-2">
        <Button variant={dirty ? "primary" : "outline"} disabled={!dirty} onClick={() => save(s)}>
          {t("common.save")}
        </Button>
        {(error || (done && !dirty)) && <span className={error ? "text-[12px] text-risk" : "text-[12px] text-muted"}>{error || t("common.saved")}</span>}
      </div>
    </div>
  );
}
