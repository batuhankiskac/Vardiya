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
    // relative: the hidden input is positioned, and without it the focus would scroll the whole page.
    <label className={cn("relative flex h-6 items-center gap-2 rounded-sm px-1.5 text-[13px] hover:bg-hover", disabled && "opacity-45")}>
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
          "flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-xs border",
          "peer-focus-visible:outline-2 peer-focus-visible:outline-offset-1 peer-focus-visible:outline-hivis",
          checked ? "border-lacivert bg-lacivert text-accent-fg" : "border-grid-strong bg-field",
        )}
      >
        {checked && <Check size={10} strokeWidth={3} />}
      </span>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {count !== undefined && <span className="text-[12px] text-subtle">{count}</span>}
    </label>
  );
}
