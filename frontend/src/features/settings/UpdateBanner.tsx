import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { X } from "lucide-react";
import { UpdateAvailable, UpdateService, type update } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { useT } from "../../i18n";

const DISMISSED_KEY = "vardiya.update-dismissed";

/** Quiet strip at the top of the app when a newer release exists. Dismissal is remembered per version. */
export function UpdateBanner() {
  const t = useT();
  const [res, setRes] = useState<update.Result | null>(null);
  const [dismissed, setDismissed] = useState(() => {
    try {
      return localStorage.getItem(DISMISSED_KEY) ?? "";
    } catch {
      return "";
    }
  });

  useEffect(() => {
    UpdateService.Latest()
      .then((r) => r.status === "available" && setRes(r))
      .catch(() => {});
    const off = Events.On(UpdateAvailable, (ev) => setRes(ev.data));
    return () => off();
  }, []);

  if (!res || res.status !== "available" || dismissed === res.latest) return null;
  const dismiss = () => {
    setDismissed(res.latest);
    try {
      localStorage.setItem(DISMISSED_KEY, res.latest);
    } catch {
      /* storage may be unavailable */
    }
  };
  return (
    <div className="flex shrink-0 items-start gap-3 border-b border-grid bg-accent-soft px-4 py-2 text-[12px]" role="status">
      <div className="min-w-0 flex-1">
        <span className="font-semibold">{t("settings.update.available", { version: res.latest })}</span>
        {res.notes && <span className="ml-2 line-clamp-2 whitespace-pre-line text-muted">{res.notes}</span>}
      </div>
      <Button size="sm" variant="primary" onClick={() => UpdateService.OpenRelease().catch(() => {})}>
        {t("settings.update.openRelease")}
      </Button>
      <button type="button" onClick={dismiss} className="flex h-6 w-6 shrink-0 cursor-default items-center justify-center text-muted hover:text-ink" aria-label={t("common.close")}>
        <X size={13} />
      </button>
    </div>
  );
}
