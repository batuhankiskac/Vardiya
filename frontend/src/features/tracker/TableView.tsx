import { useMemo, useState } from "react";
import { ArrowDown, ArrowUp } from "lucide-react";
import { cn } from "../../lib/cn";
import { stateLabels } from "../../lib/labels";
import { Badge } from "../../components/ui/badge";
import { relativeTime } from "../../lib/format";
import type { TrackedJob } from "./api";
import { isOverdue, whenLabel } from "./time";
import { boardStates } from "./BoardView";

type Key = "company" | "title" | "state" | "deadline" | "nextActionAt" | "stateChangedAt";

const columns: Array<{ key: Key; label: string }> = [
  { key: "company", label: "Firma" },
  { key: "title", label: "İlan" },
  { key: "state", label: "Durum" },
  { key: "deadline", label: "Son başvuru" },
  { key: "nextActionAt", label: "Sonraki adım" },
  { key: "stateChangedAt", label: "Güncellendi" },
];

/** Sort value; empty dates sort last in both directions (handled in compare). */
function value(j: TrackedJob, k: Key): string | number {
  if (k === "state") return boardStates.indexOf(j.state as (typeof boardStates)[number]);
  if (k === "company" || k === "title") return j[k].toLocaleLowerCase("tr");
  return j[k];
}

export function TableView({ jobs, selectedId, onSelect }: { jobs: TrackedJob[]; selectedId: number | null; onSelect: (id: number) => void }) {
  const [key, setKey] = useState<Key>("stateChangedAt");
  const [asc, setAsc] = useState(false);
  const rows = useMemo(() => {
    const out = [...jobs];
    out.sort((a, b) => {
      const x = value(a, key);
      const y = value(b, key);
      if (x === "" && y !== "") return 1; // empty last regardless of direction
      if (y === "" && x !== "") return -1;
      const c = x < y ? -1 : x > y ? 1 : 0;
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
              <td className="py-2 pr-3 font-semibold">{j.title}</td>
              <td className="py-1.5 pr-3">
                <Badge tone={j.state === "offer" ? "success" : j.state === "rejected" ? "danger" : j.state === "interview" ? "accent" : "neutral"}>
                  {stateLabels[j.state]}
                </Badge>
              </td>
              <td className={cn("py-2 pr-3", isOverdue(j.deadline) ? "font-semibold text-risk" : "text-muted")}>{whenLabel(j.deadline)}</td>
              <td className={cn("py-2 pr-3", isOverdue(j.nextActionAt) ? "font-semibold text-risk" : "text-muted")}>
                {j.nextActionAt && (
                  <span className="flex gap-2">
                    <span>{j.nextAction || "Sonraki adım"}</span>
                    <span>{whenLabel(j.nextActionAt)}</span>
                  </span>
                )}
              </td>
              <td className="py-2 pr-3 text-muted">{relativeTime(j.stateChangedAt)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {rows.length === 0 && <p className="py-8 text-[13px] text-muted">Henüz takip edilen ilan yok. Gelen Kutusu'nda bir ilanı kaydet; burada görünür.</p>}
    </div>
  );
}
