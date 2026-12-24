import { useEffect, useState } from "react";
import { useT } from "../../i18n";
import { errText } from "../../lib/errors";
import { toast } from "../../lib/toast";
import { TrackerService } from "./api";

/** Settings toggle: closing the window hides it to the tray instead of quitting. */
export function BackgroundSetting() {
  const t = useT();
  const [on, setOn] = useState(false);
  useEffect(() => {
    TrackerService.BackgroundEnabled().then(setOn).catch(() => {});
  }, []);
  return (
    <label className="flex cursor-default items-start gap-2 border-y border-grid py-3 text-[13px]">
      <input
        type="checkbox"
        className="mt-0.5"
        checked={on}
        onChange={(e) => {
          const next = e.target.checked;
          setOn(next);
          TrackerService.SetBackgroundEnabled(next).catch((err) => {
            setOn(!next);
            toast(errText(err), "error");
          });
        }}
      />
      <span>
        {t("tracker.background.title")}
        <span className="block text-[12px] text-muted">
          {t("tracker.background.hint")}
        </span>
      </span>
    </label>
  );
}
