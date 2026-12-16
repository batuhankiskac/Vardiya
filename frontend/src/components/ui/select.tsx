import type { SelectHTMLAttributes } from "react";
import { ChevronDown } from "lucide-react";
import { cn } from "../../lib/cn";

export interface SelectOption {
  value: string;
  label: string;
}

interface SelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, "onChange"> {
  options: SelectOption[];
  onValueChange: (value: string) => void;
}

/** Native select styled to match the kit (native keeps keyboard and a11y for free). */
export function Select({ options, onValueChange, className, ...props }: SelectProps) {
  return (
    <div className={cn("relative", className)}>
      <select
        className={cn(
          "h-7 w-full appearance-none rounded-md border border-border bg-elevated pr-7 pl-2 text-[13px] text-fg",
          "outline-none focus:border-accent focus:ring-2 focus:ring-accent/20",
        )}
        onChange={(e) => onValueChange(e.target.value)}
        {...props}
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
      <ChevronDown size={14} className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 text-muted" />
    </div>
  );
}
