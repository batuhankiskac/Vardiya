import { useState } from "react";
import { ApplyService, type ApplyStatus } from "../lib/api";
import { errText } from "../lib/errors";
import { useT } from "../i18n";
import { Button } from "./ui/button";

/**
 * Shown while the PDF tool (Typst) is missing: one-click install where the app
 * has a build for this computer, installing by hand as the second choice.
 */
export function TypstInstall({ status, onStatus }: { status: ApplyStatus; onStatus: (s: ApplyStatus) => void }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const install = () => {
    setBusy(true);
    setError("");
    ApplyService.InstallTypst()
      .then(onStatus)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  // A path the user typed gets its answer in the open, not under "by hand".
  const wrongPath = status.customPath ? status.typstError : "";
  const manual = <p className="selectable">{(!wrongPath && status.typstError) || status.installHint}</p>;
  const pathError = wrongPath && (
    <p role="alert" className="selectable text-warning">
      {wrongPath}
    </p>
  );
  if (!status.canInstall) return pathError || manual;
  return (
    <div className="space-y-2">
      {pathError}
      <p>{t("components.typstInstall.intro")}</p>
      <Button size="sm" variant="primary" disabled={busy} onClick={install}>
        {busy ? t("components.typstInstall.busy") : t("components.typstInstall.button", { size: status.installSizeMB })}
      </Button>
      {error && (
        <p role="alert" className="selectable text-warning">
          {error}
        </p>
      )}
      <details>
        <summary className="text-muted">{t("components.typstInstall.manual")}</summary>
        <div className="mt-1 text-muted">{manual}</div>
      </details>
    </div>
  );
}
