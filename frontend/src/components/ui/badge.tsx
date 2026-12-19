import type { HTMLAttributes } from "react";
import { cn } from "../../lib/cn";

export type BadgeTone = "neutral" | "accent" | "success" | "warning" | "danger" | "outline";

// Kind badges (Staj, Yeni mezun, Uzaktan) carry a hairline border in their own hue so they stay findable in a dense list.
// Text contrast on the badge fill (see docs/DESIGN.md "Badge contrast"): all >= 4.5:1 in both themes.
const tones: Record<BadgeTone, string> = {
  neutral: "border border-grid-strong/50 bg-hover text-ink",
  accent: "border border-lacivert/40 bg-accent-soft text-lacivert",
  success: "border border-ok/40 bg-ok/12 text-[color-mix(in_srgb,var(--ok)_70%,var(--ink))]",
  warning: "border border-warning/40 bg-warning/12 text-warning",
  danger: "border border-risk/40 bg-risk/12 text-risk",
  outline: "border border-grid-strong text-muted",
};

export function Badge({ className, tone = "neutral", ...props }: HTMLAttributes<HTMLSpanElement> & { tone?: BadgeTone }) {
  return (
    <span
      className={cn(
        "inline-flex h-[20px] shrink-0 items-center rounded-sm px-1.5 text-[12px] font-semibold whitespace-nowrap",
        tones[tone],
        className,
      )}
      {...props}
    />
  );
}
