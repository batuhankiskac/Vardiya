import type { ReactNode } from "react";
import { cn } from "../../lib/cn";

export interface TabItem<T extends string> {
  id: T;
  label: string;
  /** Optional count shown after the label. */
  badge?: ReactNode;
}

interface TabsProps<T extends string> {
  items: Array<TabItem<T>>;
  value: T;
  onChange: (id: T) => void;
  className?: string;
  /** "line" sits on a grid rule (screen tabs); "inline" is a compact switch for headers. */
  variant?: "line" | "inline";
}

/** Tab strip: the active tab is ink text over a 2px lacivert rule. */
export function Tabs<T extends string>({ items, value, onChange, className, variant = "line" }: TabsProps<T>) {
  return (
    <div role="tablist" className={cn("flex items-end gap-1", variant === "line" && "border-b border-grid", className)}>
      {items.map((t) => {
        const on = t.id === value;
        return (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={on}
            onClick={() => onChange(t.id)}
            className={cn(
              "flex items-center gap-1.5 border-b-2 px-2 text-[13px] cursor-default",
              variant === "line" ? "-mb-px h-9" : "h-7",
              on ? "border-lacivert font-semibold text-ink" : "border-transparent text-muted hover:text-ink",
            )}
          >
            {t.label}
            {t.badge !== undefined && t.badge !== null && t.badge !== false && <span className="text-[12px] font-normal text-subtle">{t.badge}</span>}
          </button>
        );
      })}
    </div>
  );
}
