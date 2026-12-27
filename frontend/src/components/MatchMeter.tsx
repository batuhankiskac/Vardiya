import { cn } from "../lib/cn";
import { useT } from "../i18n";

/*
 * The segmented match bar: Vardiya's one memorable mark. Hi-vis segments
 * fill in proportion to the score; an unscored job shows an empty outline.
 */

const BAR_SEGMENTS = 10;

function filled(score: number, segments: number): number {
  return Math.max(0, Math.min(segments, Math.round((score / 100) * segments)));
}

/**
 * A 4px vertical bar on a list row's left edge (absolute; the row must be
 * `relative`). Full row height: a faint track with the hi-vis fill rising
 * from the bottom in proportion to the score, so even low scores read.
 * Unscored jobs show an empty outline; an approximate fit is paler.
 */
export function MatchEdge({ score, scored, stale, approx, className }: { score: number; scored: boolean; stale?: boolean; approx?: boolean; className?: string }) {
  const pct = Math.max(0, Math.min(100, score));
  return (
    <span
      aria-hidden
      className={cn(
        "absolute inset-y-0 left-0 flex w-1 flex-col justify-end",
        scored ? "bg-grid" : "border-r border-dashed border-grid-strong",
        (stale || approx) && "opacity-50",
        className,
      )}
    >
      {scored && <span className="hivis-fill w-full" style={{ height: `${Math.max(pct, 4)}%` }} />}
    </span>
  );
}

/**
 * The large horizontal bar for the detail sheet. It fills once when it mounts
 * (key it by job id); reduced motion turns the fill off in CSS.
 */
export function MatchSegments({ score, stale, approx, className }: { score: number; stale?: boolean; approx?: boolean; className?: string }) {
  const t = useT();
  const n = filled(score, BAR_SEGMENTS);
  const row = (fill: boolean) =>
    Array.from({ length: BAR_SEGMENTS }, (_, i) => (
      <span key={i} className={cn("h-full flex-1", fill ? (i < n ? "hivis-fill" : "bg-transparent") : "bg-grid")} />
    ));
  return (
    <div
      role="meter"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(score)}
      aria-label={approx ? t("components.match.approx") : t("components.match.score")}
      className={cn("relative h-2.5 w-full max-w-[320px]", (stale || approx) && "opacity-50", className)}
    >
      <div className="absolute inset-0 flex gap-[3px]">{row(false)}</div>
      <div className="anim-fill absolute inset-0 flex gap-[3px]">{row(true)}</div>
    </div>
  );
}
