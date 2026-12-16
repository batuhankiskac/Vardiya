import { useEffect, useState } from "react";
import { TrackerService } from "./api";

/** Settings toggle: closing the window hides it to the tray instead of quitting. */
export function BackgroundSetting() {
  const [on, setOn] = useState(false);
  useEffect(() => {
    TrackerService.BackgroundEnabled().then(setOn).catch(() => {});
  }, []);
  return (
    <label className="flex cursor-default items-start gap-2 rounded-lg border border-border bg-elevated px-4 py-3 text-[13px]">
      <input
        type="checkbox"
        className="mt-0.5"
        checked={on}
        onChange={(e) => {
          setOn(e.target.checked);
          TrackerService.SetBackgroundEnabled(e.target.checked).catch(() => setOn(!e.target.checked));
        }}
      />
      <span>
        Arka planda çalış
        <span className="block text-[12px] text-muted">
          Pencereyi kapatınca uygulama sistem tepsisinde kalır; son tarih ve sonraki adım bildirimleri gelmeye devam eder. Çıkmak için tepsi menüsünden
          "Çıkış"ı seçin.
        </span>
      </span>
    </label>
  );
}
