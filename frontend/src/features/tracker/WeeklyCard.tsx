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
    <dl className="flex items-baseline gap-8">
      <span className="text-[13px] font-bold">Bu hafta</span>
      {items.map(([k, v]) => (
        <div key={k} className="flex items-baseline gap-1.5">
          <dd className="order-1 text-[18px] font-bold">{v}</dd>
          <dt className="order-2 text-[12px] text-muted">{k}</dt>
        </div>
      ))}
    </dl>
  );
}
