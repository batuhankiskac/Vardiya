import { CalendarClock, Hourglass } from "lucide-react";
import { cn } from "../../lib/cn";
import { stateLabels } from "../../lib/labels";
import { Badge } from "../../components/ui/badge";
import type { DeadlineGroups, DeadlineItem } from "./api";
import { whenLabel } from "./time";

const groups: Array<{ key: keyof DeadlineGroups; label: string; tone?: "danger" }> = [
  { key: "overdue", label: "Gecikmiş", tone: "danger" },
  { key: "today", label: "Bugün" },
  { key: "week", label: "Bu hafta" },
  { key: "later", label: "Daha sonra" },
];

function Row({ it, danger, onSelect }: { it: DeadlineItem; danger: boolean; onSelect: (id: number) => void }) {
  const Icon = it.kind === "deadline" ? Hourglass : CalendarClock;
  return (
    <button
      type="button"
      onClick={() => onSelect(it.jobId)}
      className="flex w-full cursor-default items-center gap-3 rounded-md px-2 py-1.5 text-left text-[13px] hover:bg-hover"
    >
      <Icon size={14} className={danger ? "text-danger" : "text-muted"} />
      <span className={cn("w-[130px] shrink-0 tabular-nums", danger && "text-danger")}>{whenLabel(it.at)}</span>
      <span className="font-medium">{it.label}</span>
      <span className="truncate text-muted">
        {it.company} · {it.title}
      </span>
      <Badge className="ml-auto" tone="outline">
        {stateLabels[it.state] ?? it.state}
      </Badge>
    </button>
  );
}

/** "Son tarihler": deadlines and next actions grouped by urgency. */
export function DeadlinesView({ data, onSelect }: { data: DeadlineGroups | null; onSelect: (id: number) => void }) {
  const total = data ? groups.reduce((n, g) => n + (data[g.key]?.length ?? 0), 0) : 0;
  return (
    <div className="min-h-0 flex-1 overflow-auto px-4 pb-4">
      {data && total === 0 && (
        <p className="py-8 text-center text-[13px] text-subtle">
          Yaklaşan son tarih ya da sonraki adım yok. Bir ilana son başvuru tarihi veya sonraki adım ekleyin.
        </p>
      )}
      {data &&
        groups.map((g) => {
          const items = data[g.key] ?? [];
          if (items.length === 0) return null;
          return (
            <section key={g.key} className="mb-4">
              <h3 className={cn("mb-1 text-[11px] font-semibold tracking-wide uppercase", g.tone === "danger" ? "text-danger" : "text-subtle")}>
                {g.label} <span className="font-normal">{items.length}</span>
              </h3>
              {items.map((it) => (
                <Row key={`${it.kind}-${it.jobId}-${it.at}`} it={it} danger={g.tone === "danger"} onSelect={onSelect} />
              ))}
            </section>
          );
        })}
    </div>
  );
}
