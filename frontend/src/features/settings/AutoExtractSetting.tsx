import { useEffect, useState } from "react";
import { PipelineService } from "../../lib/api";
import { errText } from "../../lib/errors";
import { useT } from "../../i18n";

/** Settings toggle: extract new jobs automatically after each fetch (was in the inbox toolbar). */
export function AutoExtractSetting() {
  const t = useT();
  const [on, setOn] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    PipelineService.AutoExtract().then(setOn).catch(() => {});
  }, []);
  return (
    <label className="flex cursor-default items-start gap-2 border-b border-grid py-3 text-[13px]">
      <input
        type="checkbox"
        className="mt-0.5"
        checked={on}
        onChange={(e) => {
          const next = e.target.checked;
          setOn(next);
          setError("");
          PipelineService.SetAutoExtract(next).catch((err) => {
            setOn(!next);
            setError(errText(err));
          });
        }}
      />
      <span>
        {t("settings.app.autoExtract")}
        <span className="block text-[12px] text-muted">{t("settings.app.autoExtractHint")}</span>
        {error && <span className="block text-[12px] text-risk selectable">{error}</span>}
      </span>
    </label>
  );
}
