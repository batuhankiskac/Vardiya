import { useMemo, useState } from "react";
import { ArrowDown, ArrowUp } from "lucide-react";
import { cn } from "../../lib/cn";
import { stateLabels } from "../../lib/labels";
import { Badge } from "../../components/ui/badge";
import { relativeTime } from "../../lib/format";
import { intlLocale, useT } from "../../i18n";
import type { TrackedJob } from "./api";
import { isOverdue, whenLabel } from "./time";
import { boardStates } from "./BoardView";

type Key = "company" | "title" | "state" | "deadline" | "nextActionAt" | "stateChangedAt";

const columnKeys: Key[] = ["company", "title", "state", "deadline", "nextActionAt", "stateChangedAt"];

/** Sort value; empty dates sort last in both directions (handled in compare). */
function value(j: TrackedJob, k: Key): string | number {
  if (k === "state") return boardStates.indexOf(j.state as (typeof boardStates)[number]);
  if (k === "company" || k === "title") return j[k].toLocaleLowerCase(intlLocale());
  return j[k];
}

export function TableView({ jobs, selectedId, onSelect }: { jobs: TrackedJob[]; selectedId: number | null; onSelect: (id: number) => void }) {
  const t = useT();
  const columns = columnKeys.map((key) => ({ key, label: t(`tracker.table.${key}`) }));
  const [key, setKey] = useState<Key>("stateChangedAt");
  const [asc, setAsc] = useState(false);
  const rows = useMemo(() => {
    const out = [...jobs];
    out.sort((a, b) => {
      const x = value(a, key);
      const y = value(b, key);
      if (x === "" && y !== "") return 1; // empty last regardless of direction
      if (y === "" && x !== "") return -1;
      if (key === "nextActionAt" && x === "" && !a.nextAction !== !b.nextAction) return a.nextAction ? -1 : 1; // a step without a date before none
      const c = typeof x === "string" && typeof y === "string" ? x.localeCompare(y, intlLocale()) : x < y ? -1 : x > y ? 1 : 0;
      return asc ? c : -c;
    });
    return out;
  }, [jobs, key, asc]);

  return (
    <div className="scroll-thin min-h-0 flex-1 overflow-auto px-6 pb-6">
      <table className="w-full text-left text-[13px]">
        <thead className="sticky top-0 bg-sheet text-[12px] text-muted">
          <tr>
            {columns.map((c) => (
              <th key={c.key} className="border-b border-grid py-2 pr-3 font-semibold">
                <button
                  type="button"
                  className="inline-flex cursor-default items-center gap-1 rounded-sm hover:text-ink"
                  onClick={() => {
                    if (c.key === key) setAsc(!asc);
                    else {
                      setKey(c.key);
                      setAsc(true);
                    }
                  }}
                >
                  {c.label}
                  {c.key === key && (asc ? <ArrowUp size={11} /> : <ArrowDown size={11} />)}
                </button>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((j) => (
            <tr
              key={j.id}
              onClick={() => onSelect(j.id)}
              className={cn("cursor-default border-b border-grid hover:bg-hover", j.id === selectedId && "bg-selected")}
            >
              <td className="py-2 pr-3">{j.company}</td>
              <td className="py-2 pr-3 font-semibold">
                {/* The row's click opens the job; the button is for the keyboard. */}
                <button type="button" data-job-id={j.id} className="cursor-default rounded-sm text-left">
                  {j.title}
                </button>
              </td>
              <td className="py-1.5 pr-3">
                <Badge tone={j.state === "offer" ? "success" : j.state === "rejected" ? "danger" : j.state === "interview" ? "accent" : "neutral"}>
                  {stateLabels[j.state]}
                </Badge>
              </td>
              <td className={cn("py-2 pr-3", isOverdue(j.deadline) && (j.state === "saved" || j.state === "preparing") ? "font-semibold text-risk" : "text-muted")}>{whenLabel(j.deadline)}</td>
              <td className={cn("py-2 pr-3", isOverdue(j.nextActionAt) ? "font-semibold text-risk" : "text-muted")}>
                {(j.nextActionAt || j.nextAction) && (
                  <span className="flex gap-2">
                    <span>{j.nextAction || t("tracker.table.nextActionFallback")}</span>
                    {j.nextActionAt && <span>{whenLabel(j.nextActionAt)}</span>}
                  </span>
                )}
              </td>
              <td className="py-2 pr-3 text-muted">{relativeTime(j.stateChangedAt)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {rows.length === 0 && <p className="py-8 text-[13px] text-muted">{t("tracker.table.empty")}</p>}
    </div>
  );
}
