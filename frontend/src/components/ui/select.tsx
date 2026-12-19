import type { SelectHTMLAttributes } from "react";
import { ChevronDown } from "lucide-react";
import { cn } from "../../lib/cn";

export interface SelectOption {
  value: string;
  label: string;
  /** Optional group heading; consecutive options with the same group render inside one <optgroup>. */
  group?: string;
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
        className="h-7 w-full appearance-none rounded-sm border border-grid-strong/70 bg-field pr-7 pl-2 text-[13px] text-ink focus:border-lacivert"
        onChange={(e) => onValueChange(e.target.value)}
        {...props}
      >
        {groupRuns(options).map((run, i) =>
          run.group ? (
            <optgroup key={`g${i}`} label={run.group}>
              {run.items.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </optgroup>
          ) : (
            run.items.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))
          ),
        )}
      </select>
      <ChevronDown size={14} className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 text-muted" />
    </div>
  );
}

/** Splits options into runs of consecutive items sharing the same `group`. */
function groupRuns(options: SelectOption[]): { group?: string; items: SelectOption[] }[] {
  const runs: { group?: string; items: SelectOption[] }[] = [];
  for (const o of options) {
    const last = runs[runs.length - 1];
    if (last && last.group === o.group) last.items.push(o);
    else runs.push({ group: o.group, items: [o] });
  }
  return runs;
}
