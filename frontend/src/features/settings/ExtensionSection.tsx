import { useEffect, useState } from "react";
import { Copy, RefreshCw } from "lucide-react";
import { ClipService, type ClipStatus } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { copyText } from "../../lib/clipboard";
import { errText } from "../../lib/errors";
import { openExternal } from "../../lib/openExternal";
import { useStoredValue } from "../../lib/useQueue";
import { useLocale, useT, whenLocaleSaved } from "../../i18n";

const GUIDE = "https://github.com/batuhankiskac/Vardiya/blob/main/extension/README.md";

/** Switch and token of the browser extension that sends the open posting to the app. */
export function ExtensionSection() {
  const t = useT();
  const locale = useLocale();
  const [st, setSt] = useState<ClipStatus | null>(null);
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");
  const { value: enabled, change, loaded } = useStoredValue<boolean>(
    false,
    (on: boolean) => ClipService.SetEnabled(on).then(setSt),
    (e) => setError(errText(e)),
  );

  useEffect(() => {
    // The error text is written by Go in the stored language.
    whenLocaleSaved()
      .then(() => ClipService.Status())
      .then((s) => {
        setSt(s);
        loaded(s.enabled);
        setError("");
      })
      .catch((e) => setError(errText(e)));
  }, [locale, loaded]);

  const act = (call: Promise<ClipStatus>, done = "") => {
    setMsg("");
    setError("");
    call
      .then((s) => {
        setSt(s);
        setMsg(done);
      })
      .catch((e) => setError(errText(e)));
  };
  const copy = () => {
    setError("");
    ClipService.Token()
      .then(copyText)
      .then((ok) => setMsg(ok ? t("settings.extension.copied") : ""))
      .catch((e) => setError(errText(e)));
  };

  return (
    <div className="space-y-3 border-y border-grid py-3 text-[13px]">
      <label className="flex cursor-default items-start gap-2">
        <input type="checkbox" className="mt-0.5" checked={enabled} disabled={!st} onChange={(e) => {
            setMsg("");
            setError("");
            change(e.target.checked);
          }} />
        <span>
          {t("settings.extension.enable")} {st?.running && <Badge tone="success">{t("settings.extension.running")}</Badge>}
          <span className="block text-[12px] text-muted">{t("settings.extension.enableHint")}</span>
        </span>
      </label>
      {st?.running && (
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="outline" onClick={copy}>
            <Copy size={12} />
            {t("settings.extension.copyToken")}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => act(ClipService.NewToken(), t("settings.extension.renewed"))}>
            <RefreshCw size={12} />
            {t("settings.extension.renew")}
          </Button>
        </div>
      )}
      <button type="button" className="cursor-default rounded-sm text-[12px] font-semibold text-lacivert hover:underline" onClick={() => openExternal(GUIDE)}>
        {t("settings.extension.install")}
      </button>
      {msg && <p className="text-[12px] text-muted">{msg}</p>}
      {(error || st?.error) && <p className="selectable text-[12px] text-risk">{error || st?.error}</p>}
    </div>
  );
}
