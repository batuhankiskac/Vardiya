import type { WeeklySummary } from "./api";

/** This week's funnel: applications sent, responses, interviews. */
export function WeeklyCard({ summary }: { summary: WeeklySummary | null }) {
  const items: Array<[string, number]> = [
    ["Gönderilen başvuru", summary?.applied ?? 0],
    ["Yanıt", summary?.responses ?? 0],
    ["Mülakat", summary?.interviews ?? 0],
    ["Teklif", summary?.offers ?? 0],
  ];
  return (
    <div className="flex items-center gap-6 rounded-lg border border-border bg-panel/60 px-4 py-2.5">
      <span className="text-[11px] font-semibold tracking-wide text-subtle uppercase">Bu hafta</span>
      {items.map(([k, v]) => (
        <div key={k} className="flex items-baseline gap-1.5">
          <span className="text-[18px] font-semibold tabular-nums">{v}</span>
          <span className="text-[12px] text-muted">{k}</span>
        </div>
      ))}
    </div>
  );
}
