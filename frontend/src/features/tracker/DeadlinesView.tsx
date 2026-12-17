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
      className="grid w-full cursor-default grid-cols-[16px_130px_minmax(0,1fr)_auto] items-center gap-x-3 border-b border-grid px-2 py-2 text-left text-[13px] hover:bg-hover"
    >
      <Icon size={14} className={danger ? "text-risk" : "text-muted"} />
      <span className={cn("text-right", danger && "font-semibold text-risk")}>{whenLabel(it.at)}</span>
      <span className="flex min-w-0 gap-x-3 truncate">
        <span className="font-semibold">{it.label}</span>
        <span>{it.company}</span>
        <span className="truncate text-muted">{it.title}</span>
      </span>
      <Badge tone="outline">
        {stateLabels[it.state] ?? it.state}
      </Badge>
    </button>
  );
}

/** "Son tarihler": deadlines and next actions grouped by urgency. */
export function DeadlinesView({ data, onSelect }: { data: DeadlineGroups | null; onSelect: (id: number) => void }) {
  const total = data ? groups.reduce((n, g) => n + (data[g.key]?.length ?? 0), 0) : 0;
  return (
    <div className="scroll-thin min-h-0 flex-1 overflow-auto px-6 pb-6">
      {data && total === 0 && (
        <p className="py-8 text-[13px] text-muted">
          Yaklaşan son tarih ya da sonraki adım yok. Bir ilanın Takip bölümüne son başvuru tarihi ya da sonraki adım ekle.
        </p>
      )}
      {data &&
        groups.map((g) => {
          const items = data[g.key] ?? [];
          if (items.length === 0) return null;
          return (
            <section key={g.key} className="pt-5">
              <h3 className={cn("flex items-baseline gap-2 border-b border-grid pb-1.5 text-[15px] font-bold", g.tone === "danger" && "text-risk")}>
                {g.label} <span className="text-[13px] font-normal text-muted">{items.length}</span>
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
