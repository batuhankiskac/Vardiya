import type { ReactNode } from "react";
import { Check } from "lucide-react";
import { cn } from "../../lib/cn";

interface CheckboxProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: ReactNode;
  count?: number;
  disabled?: boolean;
}

/** A dense checkbox row with an optional right-aligned count (facet item). */
export function Checkbox({ checked, onChange, label, count, disabled }: CheckboxProps) {
  return (
    <label
      className={cn(
        "flex h-6 items-center gap-2 rounded px-1.5 text-[12.5px] hover:bg-hover",
        disabled && "opacity-50",
      )}
    >
      <input
        type="checkbox"
        className="peer sr-only"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span
        aria-hidden
        className={cn(
          "flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-[4px] border",
          "peer-focus-visible:ring-2 peer-focus-visible:ring-accent/40",
          checked ? "border-accent bg-accent text-accent-fg" : "border-subtle/60 bg-elevated",
        )}
      >
        {checked && <Check size={10} strokeWidth={3} />}
      </span>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {count !== undefined && <span className="text-[11px] tabular-nums text-subtle">{count}</span>}
    </label>
  );
}
