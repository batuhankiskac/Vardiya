import { useT } from "../../i18n";
import type { WeeklySummary } from "./api";

/** This week's funnel: applications sent, responses, interviews. */
export function WeeklyCard({ summary }: { summary: WeeklySummary | null }) {
  const t = useT();
  const items: Array<[string, number]> = [
    [t("tracker.weekly.applied"), summary?.applied ?? 0],
    [t("tracker.weekly.responses"), summary?.responses ?? 0],
    [t("tracker.weekly.interviews"), summary?.interviews ?? 0],
    [t("tracker.weekly.offers"), summary?.offers ?? 0],
  ];
  return (
    <dl className="flex flex-wrap items-baseline gap-x-8 gap-y-0.5">
      <span className="text-[13px] font-bold">{t("tracker.weekly.title")}</span>
      {items.map(([k, v]) => (
        <div key={k} className="flex items-baseline gap-1.5">
          <dd className="order-1 text-[18px] font-bold">{v}</dd>
          <dt className="order-2 text-[12px] text-muted">{k}</dt>
        </div>
      ))}
    </dl>
  );
}
