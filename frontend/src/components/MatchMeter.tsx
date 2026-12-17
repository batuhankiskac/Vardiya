import { cn } from "../lib/cn";

/*
 * The segmented match bar: Vardiya's one memorable mark. Hi-vis segments
 * fill in proportion to the score; an unscored job shows an empty outline.
 */

const EDGE_SEGMENTS = 5;
const BAR_SEGMENTS = 10;

function filled(score: number, segments: number): number {
  return Math.max(0, Math.min(segments, Math.round((score / 100) * segments)));
}

/**
 * A 4px vertical bar for a list row's left edge (absolute; the row must be
 * `relative`). Segments fill from the bottom.
 */
export function MatchEdge({ score, scored, stale, className }: { score: number; scored: boolean; stale?: boolean; className?: string }) {
  const n = scored ? filled(score, EDGE_SEGMENTS) : 0;
  return (
    <span aria-hidden className={cn("absolute inset-y-1.5 left-0 flex w-1 flex-col-reverse gap-px", stale && "opacity-50", className)}>
      {Array.from({ length: EDGE_SEGMENTS }, (_, i) => (
        <span
          key={i}
          className={cn("min-h-0 flex-1", !scored ? "border-y border-r border-grid-strong/70" : i < n ? "bg-hivis" : "bg-grid")}
        />
      ))}
    </span>
  );
}

/**
 * The large horizontal bar for the detail sheet. It fills once when it mounts
 * (key it by job id); reduced motion turns the fill off in CSS.
 */
export function MatchSegments({ score, stale, className }: { score: number; stale?: boolean; className?: string }) {
  const n = filled(score, BAR_SEGMENTS);
  const row = (fill: boolean) =>
    Array.from({ length: BAR_SEGMENTS }, (_, i) => (
      <span key={i} className={cn("h-full flex-1", fill ? (i < n ? "bg-hivis" : "bg-transparent") : "bg-grid")} />
    ));
  return (
    <div
      role="meter"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(score)}
      aria-label="Uygunluk puanı"
      className={cn("relative h-2.5 w-full max-w-[320px]", stale && "opacity-50", className)}
    >
      <div className="absolute inset-0 flex gap-[3px]">{row(false)}</div>
      <div className="anim-fill absolute inset-0 flex gap-[3px]">{row(true)}</div>
    </div>
  );
}
