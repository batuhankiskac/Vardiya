import { cn } from "../../lib/cn";
import { fmtNumber, useT } from "../../i18n";

/** Horizontal bar list: label, bar scaled to the largest value, count. Hand rolled to keep the bundle small. */
export function BarList({ title, rows, labelOf, max, className }: { title: string; rows: Array<{ value: string; count: number }>; labelOf?: (v: string) => string; max?: number; className?: string }) {
  const t = useT();
  const top = max ?? Math.max(1, ...rows.map((r) => r.count));
  return (
    <section className={cn("border-t border-grid pt-4", className)}>
      <h3 className="mb-2 text-[15px] font-bold">{title}</h3>
      {rows.length === 0 && <p className="text-[13px] text-muted">{t("insights.charts.noData")}</p>}
      <ul className="space-y-1">
        {rows.map((r) => (
          <li key={r.value} className="grid grid-cols-[minmax(0,9rem)_1fr_2.5rem] items-center gap-2 text-[12px]">
            <span className="truncate text-muted" title={labelOf ? labelOf(r.value) : r.value}>
              {labelOf ? labelOf(r.value) : r.value || "—"}
            </span>
            <span className="h-2 overflow-hidden bg-hover">
              <span className="block h-full bg-lacivert" style={{ width: `${Math.max(2, (r.count / top) * 100)}%` }} />
            </span>
            <span className="text-right">{fmtNumber(r.count)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Tiny column chart over equally spaced values (weekly buckets). */
export function Sparkline({ values, width = 96, height = 22, className, title }: { values: number[]; width?: number; height?: number; className?: string; title?: string }) {
  const max = Math.max(1, ...values);
  const w = width / Math.max(values.length, 1);
  return (
    <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} className={cn("text-accent", className)} role="img" aria-label={title}>
      {title && <title>{title}</title>}
      {values.map((v, i) => {
        const h = v === 0 ? 1 : Math.max(2, (v / max) * (height - 2));
        return <rect key={i} x={i * w + 0.5} y={height - h} width={Math.max(1, w - 1.5)} height={h} rx={1} fill="currentColor" opacity={v === 0 ? 0.25 : 0.85} />;
      })}
    </svg>
  );
}

/** A number with a caption. */
export function Stat({ label, value, hint }: { label: string; value: string | number; hint?: string }) {
  return (
    <div className="border-t border-grid pt-3">
      <div className="text-[18px] leading-tight font-bold">{value}</div>
      <div className="text-[12px] text-muted">{label}</div>
      {hint && <div className="text-[12px] text-subtle">{hint}</div>}
    </div>
  );
}
