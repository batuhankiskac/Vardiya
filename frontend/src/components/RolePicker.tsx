import { Checkbox } from "./ui/checkbox";
import { roleGroups, roleLabels } from "../lib/labels";

interface Props {
  value: string[];
  onChange: (next: string[]) => void;
  /** Number of columns for the role checkboxes inside a group. */
  columns?: 1 | 2 | 3;
}

/** Grouped role-category checkboxes shared by onboarding and the profile (group headers instead of a flat tech-first list). */
export function RolePicker({ value, onChange, columns = 2 }: Props) {
  const toggle = (r: string, on: boolean) => onChange(on ? (value.includes(r) ? value : [...value, r]) : value.filter((x) => x !== r));
  const grid = columns === 3 ? "grid-cols-3" : columns === 2 ? "grid-cols-2" : "grid-cols-1";
  return (
    <div className="space-y-2.5">
      {roleGroups.map((g) => (
        <div key={g.title}>
          <div className="mb-0.5 px-1.5 text-[12px] font-semibold text-muted">{g.title}</div>
          <div className={`grid ${grid}`}>
            {g.roles.map((r) => (
              <Checkbox key={r} label={roleLabels[r]} checked={value.includes(r)} onChange={(on) => toggle(r, on)} />
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}
