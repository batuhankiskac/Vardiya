import { useMemo } from "react";
import { cn } from "../../lib/cn";
import { fraction, parseDay, startOfDay } from "./dates";
import { monthNames, type ProgramView } from "./api";

const MONTHS = 12;

/**
 * Gantt-like year timeline: one row per program, a bar for its (current or
 * next) application window, a marker for today. Verified windows are solid,
 * estimated ones striped.
 */
export function TimelineView({ items, selectedId, onSelect }: { items: ProgramView[]; selectedId: number | null; onSelect: (id: number) => void }) {
  const today = startOfDay(new Date());
  const from = new Date(today.getFullYear(), today.getMonth(), 1);
  const to = new Date(from.getFullYear(), from.getMonth() + MONTHS, 1);
  const months = useMemo(() => Array.from({ length: MONTHS }, (_, i) => new Date(from.getFullYear(), from.getMonth() + i, 1)), [from.getTime()]); // eslint-disable-line react-hooks/exhaustive-deps
  const todayPct = fraction(today, from, to) * 100;

  return (
    <div className="min-h-0 flex-1 overflow-auto px-4 pb-4">
      <div className="min-w-[760px]">
        <div className="sticky top-0 z-10 flex border-b border-border bg-bg">
          <div className="w-[230px] shrink-0" />
          <div className="relative flex min-w-0 flex-1">
            {months.map((m) => (
              <div key={m.getTime()} className="flex-1 border-l border-border/60 px-1 py-1 text-[11px] text-subtle">
                {monthNames[m.getMonth()]}
                {m.getMonth() === 0 && <span className="ml-1 text-fg/70">{m.getFullYear()}</span>}
              </div>
            ))}
          </div>
        </div>
        {items.map((it) => (
          <Row key={it.program.id} it={it} from={from} to={to} todayPct={todayPct} months={months.length} selected={selectedId === it.program.id} onSelect={onSelect} />
        ))}
      </div>
    </div>
  );
}

function Row({ it, from, to, todayPct, months, selected, onSelect }: { it: ProgramView; from: Date; to: Date; todayPct: number; months: number; selected: boolean; onSelect: (id: number) => void }) {
  const open = parseDay(it.window.open);
  const close = parseDay(it.window.close);
  const barStart = open ?? close;
  // A window with one known end gets a short bar so it is still visible.
  const barEnd = close ? new Date(close.getFullYear(), close.getMonth(), close.getDate() + 1) : open ? new Date(open.getFullYear(), open.getMonth(), open.getDate() + 14) : null;
  let bar: { left: number; width: number } | null = null;
  if (barStart && barEnd && barEnd > from && barStart < to) {
    const l = fraction(barStart, from, to) * 100;
    const r = fraction(barEnd, from, to) * 100;
    bar = { left: l, width: Math.max(r - l, 0.8) };
  }
  const verified = it.window.confidence === "verified";
  const live = it.tracking.status === "open";
  return (
    <button
      type="button"
      onClick={() => onSelect(it.program.id)}
      className={cn("flex w-full cursor-default items-center border-b border-border/40 text-left hover:bg-hover", selected && "bg-selected")}
    >
      <div className="w-[230px] shrink-0 truncate px-1 py-1.5 text-[12.5px]">
        <span className="font-medium">{it.program.company}</span>
        <span className="text-muted"> · {it.program.name}</span>
      </div>
      <div className="relative h-7 min-w-0 flex-1">
        {Array.from({ length: months }, (_, i) => (
          <div key={i} className="absolute inset-y-0 border-l border-border/40" style={{ left: `${(i / months) * 100}%` }} />
        ))}
        {bar && (
          <div
            className={cn(
              "absolute top-1.5 h-4 rounded-sm",
              live ? "bg-success" : verified ? "bg-accent" : "bg-accent/35 [background-image:repeating-linear-gradient(45deg,transparent_0_4px,rgb(255_255_255/0.25)_4px_8px)]",
              it.tracking.tracked && "ring-1 ring-accent",
            )}
            style={{ left: `${bar.left}%`, width: `${bar.width}%` }}
            title={`${it.program.company}: ${it.window.open || "?"} – ${it.window.close || "?"}${verified ? "" : " (tahmini)"}`}
          />
        )}
        <div className="absolute inset-y-0 w-px bg-danger" style={{ left: `${todayPct}%` }} />
      </div>
    </button>
  );
}
