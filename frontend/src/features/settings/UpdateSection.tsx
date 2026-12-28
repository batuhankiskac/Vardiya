import { useEffect, useState } from "react";
import { SystemService, UpdateService, type update } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { useT } from "../../i18n";

type Result = update.Result;

/** Settings → Güncellemeler: manual check, daily auto-check switch, link to the release page. No auto-install. */
export function UpdateSection({ active }: { active: boolean }) {
  const t = useT();
  const [version, setVersion] = useState("");
  const [auto, setAuto] = useState(true);
  const [res, setRes] = useState<Result | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    SystemService.Info()
      .then((i) => setVersion(i.version))
      .catch(() => {});
    UpdateService.AutoEnabled()
      .then(setAuto)
      .catch(() => {});
  }, []);
  // The daily check may have run while another screen was open.
  useEffect(() => {
    if (!active) return;
    UpdateService.Latest()
      .then((r) => r.status && setRes(r))
      .catch(() => {});
  }, [active]);

  const check = () => {
    setBusy(true);
    setError("");
    UpdateService.Check()
      .then(setRes)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <div className="border-y border-grid">
      <div className="flex flex-wrap items-center gap-3 border-b border-grid py-3 text-[13px]">
        <span>{t("app.rail.versionN", { version: version || "…" })}</span>
        <Button variant="outline" onClick={check} disabled={busy}>
          {busy ? t("settings.update.checking") : t("settings.update.check")}
        </Button>
        {res?.status === "up-to-date" && <span className="text-[12px] text-muted">{t("settings.update.upToDate", { version: res.latest })}</span>}
        {res?.status === "unavailable" && <span className="text-[12px] text-muted">{t("settings.update.unavailable")}</span>}
        {res?.status === "available" && (
          <>
            <span className="text-[12px] font-semibold text-lacivert">{t("settings.update.available", { version: res.latest })}</span>
            <Button variant="primary" onClick={() => UpdateService.OpenRelease().catch((e) => setError(errText(e)))}>
              {t("settings.update.openRelease")}
            </Button>
          </>
        )}
        {res?.status === "available" && res.notes && <p className="basis-full whitespace-pre-line text-[12px] text-muted">{res.notes}</p>}
        {error && <span className="basis-full text-[12px] text-risk selectable">{error}</span>}
      </div>
      <label className="flex cursor-default items-start gap-2 py-3 text-[13px]">
        <input
          type="checkbox"
          className="mt-0.5"
          checked={auto}
          onChange={(e) => {
            const next = e.target.checked;
            setAuto(next);
            UpdateService.SetAutoEnabled(next).catch((err) => {
              setAuto(!next);
              toast(errText(err), "error");
            });
          }}
        />
        <span>
          {t("settings.update.auto")}
          <span className="block text-[12px] text-muted">{t("settings.update.autoHint")}</span>
        </span>
      </label>
    </div>
  );
}
