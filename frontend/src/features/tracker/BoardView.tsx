import { useState } from "react";
import { Building2, CalendarClock, StickyNote } from "lucide-react";
import { cn } from "../../lib/cn";
import { stateLabels } from "../../lib/labels";
import { Badge } from "../../components/ui/badge";
import type { TrackedJob } from "./api";
import { isOverdue, whenLabel } from "./time";

export const boardStates = ["saved", "preparing", "applied", "interview", "offer", "rejected"] as const;

interface Props {
  jobs: TrackedJob[];
  selectedId: number | null;
  onSelect: (id: number) => void;
  onMove: (id: number, state: string) => void;
}

function Card({ job, selected, onSelect }: { job: TrackedJob; selected: boolean; onSelect: () => void }) {
  const overdue = isOverdue(job.deadline) && (job.state === "saved" || job.state === "preparing");
  return (
    <div
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData("text/plain", String(job.id));
        e.dataTransfer.effectAllowed = "move";
      }}
      onClick={onSelect}
      className={cn(
        "rounded-md border border-border bg-elevated px-2.5 py-2 text-left text-[12px] cursor-default select-none",
        "hover:border-accent/60",
        selected && "border-accent ring-2 ring-accent/20",
      )}
    >
      <div className="flex items-center gap-1 text-muted">
        <Building2 size={11} />
        <span className="truncate">{job.company}</span>
        {job.matchScore >= 0 && <Badge className="ml-auto" tone="outline">{job.matchScore}</Badge>}
      </div>
      <div className="mt-0.5 line-clamp-2 text-[13px] leading-snug font-medium">{job.title}</div>
      {job.deadline && (job.state === "saved" || job.state === "preparing") && (
        <div className={cn("mt-1.5 flex items-center gap-1", overdue ? "text-danger" : "text-muted")}>
          <CalendarClock size={11} /> Son başvuru {whenLabel(job.deadline)}
        </div>
      )}
      {job.nextActionAt && (
        <div className={cn("mt-1 flex items-center gap-1", isOverdue(job.nextActionAt) ? "text-danger" : "text-accent")}>
          <CalendarClock size={11} /> {job.nextAction || "Sonraki adım"} · {whenLabel(job.nextActionAt)}
        </div>
      )}
      {job.hasNotes && <StickyNote size={11} className="mt-1 text-subtle" />}
    </div>
  );
}

/** Kanban board; native HTML5 drag-and-drop between columns. */
export function BoardView({ jobs, selectedId, onSelect, onMove }: Props) {
  const [over, setOver] = useState<string | null>(null);
  return (
    <div className="flex min-h-0 flex-1 gap-3 overflow-x-auto px-4 pb-4">
      {boardStates.map((st) => {
        const col = jobs.filter((j) => j.state === st);
        return (
          <div
            key={st}
            onDragOver={(e) => {
              e.preventDefault();
              setOver(st);
            }}
            onDragLeave={() => setOver((o) => (o === st ? null : o))}
            onDrop={(e) => {
              e.preventDefault();
              setOver(null);
              const id = Number(e.dataTransfer.getData("text/plain"));
              const job = jobs.find((j) => j.id === id);
              if (job && job.state !== st) onMove(id, st);
            }}
            className={cn("flex w-[230px] shrink-0 flex-col rounded-lg bg-panel/60", over === st && "bg-accent-soft")}
          >
            <div className="flex items-center gap-2 px-3 py-2 text-[12px] font-medium">
              {stateLabels[st]}
              <span className="text-subtle tabular-nums">{col.length}</span>
            </div>
            <div className="flex min-h-[60px] flex-1 flex-col gap-2 overflow-y-auto px-2 pb-2">
              {col.map((j) => (
                <Card key={j.id} job={j} selected={j.id === selectedId} onSelect={() => onSelect(j.id)} />
              ))}
            </div>
          </div>
        );
      })}
    </div>
  );
}
