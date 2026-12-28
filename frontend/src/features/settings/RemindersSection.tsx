import { useCallback, useEffect, useState } from "react";
import { RemindService, remind, type PermissionInfo } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Badge } from "../../components/ui/badge";
import { BackgroundSetting } from "../tracker/BackgroundSetting";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { useStoredValue } from "../../lib/useQueue";
import { useLocale, useT, whenLocaleSaved, type MessageKey } from "../../i18n";

const defaults: remind.Config = { interview: true, deadline: true, followUp: true, quietOn: true, quietStart: "22:00", quietEnd: "08:00" };

const kinds: Array<{ key: "interview" | "deadline" | "followUp"; title: MessageKey; hint: MessageKey }> = [
  { key: "interview", title: "settings.reminders.interview", hint: "settings.reminders.interviewHint" },
  { key: "deadline", title: "settings.reminders.deadline", hint: "settings.reminders.deadlineHint" },
  { key: "followUp", title: "settings.reminders.followUp", hint: "settings.reminders.followUpHint" },
];

const pad = (n: number) => String(n).padStart(2, "0");
const hours = Array.from({ length: 24 }, (_, i) => pad(i));
const minuteSteps = Array.from({ length: 12 }, (_, i) => pad(i * 5));

const selectClass = "h-7 rounded-sm border border-grid-strong/70 bg-field px-1.5 text-[13px] text-ink tabular-nums focus:border-lacivert";

/**
 * 24-hour "HH:MM" picker made of two native selects. `<input type="time">`
 * follows the WebKit/OS locale inside the Wails webview (it showed "10:00 PM"
 * for Turkish users), so it is not used. The value format stays "HH:MM".
 */
function ClockSelect({ value, onChange, label }: { value: string; onChange: (v: string) => void; label: string }) {
  const [h = "00", m = "00"] = value.split(":");
  // Keep a stored minute that is not on the 5-minute grid selectable.
  const minutes = minuteSteps.includes(m) ? minuteSteps : [...minuteSteps, m].sort();
  return (
    <span className="flex items-center gap-0.5" role="group" aria-label={label}>
      <select className={selectClass} value={h} onChange={(e) => onChange(`${e.target.value}:${m}`)} aria-label={`${label} (hh)`}>
        {hours.map((x) => (
          <option key={x} value={x}>
            {x}
          </option>
        ))}
      </select>
      <span>:</span>
      <select className={selectClass} value={m} onChange={(e) => onChange(`${h}:${e.target.value}`)} aria-label={`${label} (mm)`}>
        {minutes.map((x) => (
          <option key={x} value={x}>
            {x}
          </option>
        ))}
      </select>
    </span>
  );
}

/** Settings → reminders: per-kind switches, quiet hours, notification permission and a test button. */
export function RemindersSection() {
  const t = useT();
  const locale = useLocale();
  const [perm, setPerm] = useState<PermissionInfo | null>(null);
  const [error, setError] = useState("");
  const { value: cfg, change, loaded, ready } = useStoredValue<remind.Config>(defaults, RemindService.SaveConfig, (e) => setError(errText(e)));

  const loadPerm = useCallback(() => {
    RemindService.Permission()
      .then(setPerm)
      .catch(() => {});
  }, []);
  useEffect(() => {
    RemindService.Config()
      .then(loaded)
      .catch((e) => setError(errText(e)));
  }, [loaded]);
  // perm.message is rendered by Go in the stored UI language: reload after a switch is saved.
  useEffect(() => {
    whenLocaleSaved().then(loadPerm);
  }, [loadPerm, locale]);

  const save = (next: remind.Config) => {
    setError("");
    change(next);
  };

  return (
    <div className="border-y border-grid">
      {/* Every switch stores all of them: before they are read these are only the defaults. */}
      <fieldset disabled={!ready} className="min-w-0">
      {kinds.map((k) => (
        <label key={k.key} className="flex cursor-default items-start gap-2 border-b border-grid py-3 text-[13px]">
          <input type="checkbox" className="mt-0.5" checked={cfg[k.key]} onChange={(e) => save({ ...cfg, [k.key]: e.target.checked })} />
          <span>
            {t(k.title)}
            <span className="block text-[12px] text-muted">{t(k.hint)}</span>
          </span>
        </label>
      ))}

      <div className="border-b border-grid py-3 text-[13px]">
        <label className="flex cursor-default items-start gap-2">
          <input type="checkbox" className="mt-0.5" checked={cfg.quietOn} onChange={(e) => save({ ...cfg, quietOn: e.target.checked })} />
          <span>
            {t("settings.reminders.quiet")}
            <span className="block text-[12px] text-muted">{t("settings.reminders.quietHint")}</span>
          </span>
        </label>
        {cfg.quietOn && (
          <div className="mt-2 flex items-center gap-2 pl-6 text-[12px] text-muted">
            {t("settings.reminders.quietFrom") && <span>{t("settings.reminders.quietFrom")}</span>}
            <ClockSelect value={cfg.quietStart} onChange={(v) => save({ ...cfg, quietStart: v })} label={t("settings.reminders.quietStart")} />
            <span>{t("settings.reminders.quietBetween")}</span>
            <ClockSelect value={cfg.quietEnd} onChange={(v) => save({ ...cfg, quietEnd: v })} label={t("settings.reminders.quietEnd")} />
            {t("settings.reminders.quietAfter") && <span>{t("settings.reminders.quietAfter")}</span>}
          </div>
        )}
      </div>
      </fieldset>

      <div className="flex flex-wrap items-center gap-3 border-b border-grid py-3 text-[13px]">
        <span className="font-semibold">{t("settings.reminders.permission")}</span>
        {perm &&
          (!perm.supported ? (
            <Badge tone="outline">{t("settings.reminders.unsupported")}</Badge>
          ) : perm.granted ? (
            <Badge tone="success">{t("settings.reminders.granted")}</Badge>
          ) : (
            <Badge tone="warning">{t("settings.reminders.notGranted")}</Badge>
          ))}
        {perm?.supported && !perm.granted && (
          <Button
            variant="outline"
            onClick={() =>
              RemindService.RequestPermission()
                .then(setPerm)
                .catch((e) => {
                  setError(errText(e));
                  loadPerm();
                })
            }
          >
            {t("settings.reminders.askPermission")}
          </Button>
        )}
        <Button
          variant="outline"
          onClick={() =>
            RemindService.SendTest().then(
              () => {
                setError("");
                toast(t("settings.reminders.testSent"));
              },
              (e) => setError(errText(e)),
            )
          }
        >
          {t("settings.reminders.sendTest")}
        </Button>
        {perm && <span className="min-w-0 basis-full text-[12px] text-muted">{perm.message}</span>}
      </div>
      {error && <div className="py-2 text-[12px] text-risk selectable">{error}</div>}
      <BackgroundSetting />
    </div>
  );
}
