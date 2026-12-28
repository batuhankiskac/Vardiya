import { useMemo } from "react";
import { cn } from "../../lib/cn";
import { dayLabel, fraction, parseDay, startOfDay } from "./dates";
import { monthName, type ProgramView } from "./api";
import { programStatus } from "../../lib/vocab.generated";
import { useT } from "../../i18n";

const MONTHS = 12;

/**
 * Gantt-like year timeline: one row per program, a bar for its (current or
 * next) application window, a marker for today. Verified windows are solid,
 * estimated ones striped.
 */
export function TimelineView({ items, selectedId, onSelect }: { items: ProgramView[]; selectedId: number | null; onSelect: (id: number) => void }) {
  const t = useT();
  const today = startOfDay(new Date());
  const from = new Date(today.getFullYear(), today.getMonth(), 1);
  const to = new Date(from.getFullYear(), from.getMonth() + MONTHS, 1);
  const months = useMemo(() => Array.from({ length: MONTHS }, (_, i) => new Date(from.getFullYear(), from.getMonth() + i, 1)), [from.getTime()]); // eslint-disable-line react-hooks/exhaustive-deps
  const todayPct = fraction(today, from, to) * 100;

  return (
    <div className="scroll-thin min-h-0 flex-1 overflow-auto border-t border-grid px-6 pb-6">
      <div className="min-w-[760px]">
        <div className="sticky top-0 z-10 flex border-b border-grid bg-sheet">
          <div className="w-[230px] shrink-0" />
          <div className="relative flex min-w-0 flex-1">
            {months.map((m) => (
              <div key={m.getTime()} className="flex-1 border-l border-grid px-1.5 py-1.5 text-[12px] text-muted">
                {monthName(m.getMonth())}
                {m.getMonth() === 0 && <span className="ml-1 font-semibold text-ink">{m.getFullYear()}</span>}
              </div>
            ))}
            <span
              className="absolute bottom-0 -translate-x-1/2 rounded-xs bg-hivis px-1 text-[11px] leading-[15px] font-semibold text-hivis-ink"
              style={{ left: `${todayPct}%` }}
            >
              {t("programs.timeline.today")}
            </span>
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
  const t = useT();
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
  const live = it.tracking.status === programStatus.Open;
  return (
    <button
      type="button"
      data-program-id={it.program.id}
      onClick={() => onSelect(it.program.id)}
      className={cn("flex w-full cursor-default items-center border-b border-grid text-left hover:bg-hover", selected && "bg-selected")}
    >
      <div className="flex w-[230px] shrink-0 gap-2 truncate px-1 py-1.5 text-[13px]">
        <span className="shrink-0 font-semibold">{it.program.company}</span>
        <span className="truncate text-muted">{it.program.name}</span>
      </div>
      <div className="relative h-7 min-w-0 flex-1">
        {Array.from({ length: months }, (_, i) => (
          <div key={i} className="absolute inset-y-0 border-l border-grid" style={{ left: `${(i / months) * 100}%` }} />
        ))}
        {bar && (
          <div
            className={cn(
              "absolute top-1.5 h-4 rounded-xs",
              live ? "bg-ok" : verified ? "bg-lacivert" : "hatch",
              it.tracking.tracked && "outline outline-1 outline-offset-1 outline-ink/50",
            )}
            style={{ left: `${bar.left}%`, width: `${bar.width}%` }}
            title={t(verified ? "programs.timeline.barTitle" : "programs.timeline.barTitleEstimated", { company: it.program.company, open: it.window.open ? dayLabel(it.window.open, true) : "?", close: it.window.close ? dayLabel(it.window.close, true) : "?" })}
          />
        )}
        <div aria-hidden className="absolute inset-y-0 w-[2px] -translate-x-1/2 hivis-fill" style={{ left: `${todayPct}%` }} />
      </div>
    </button>
  );
}
