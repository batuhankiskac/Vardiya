import { useEffect, useRef, useState } from "react";
import { Building2, CalendarClock, StickyNote } from "lucide-react";
import { cn } from "../../lib/cn";
import { stateLabels } from "../../lib/labels";
import { useT } from "../../i18n";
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
  const t = useT();
  const overdue = isOverdue(job.deadline) && (job.state === "saved" || job.state === "preparing");
  return (
    <div
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData("text/plain", String(job.id));
        e.dataTransfer.effectAllowed = "move";
      }}
      onClick={onSelect}
      tabIndex={0}
      role="button"
      aria-pressed={selected}
      data-job-id={job.id}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onSelect();
        }
      }}
      className={cn(
        "rounded-sm border border-grid bg-sheet px-2.5 py-2 text-left text-[12px] cursor-default select-none",
        "hover:border-grid-strong",
        selected && "border-lacivert bg-accent-soft",
      )}
    >
      <div className="flex items-center gap-1 text-muted">
        <Building2 size={11} className="shrink-0" />
        <span className="truncate">{job.company}</span>
        {job.matchScore >= 0 && (
          <span className="num ml-auto font-bold text-ink" title={t("tracker.board.scoreTitle")}>
            {job.matchScore}
          </span>
        )}
      </div>
      <div className="mt-0.5 line-clamp-2 text-[13px] leading-snug font-semibold">{job.title}</div>
      {job.deadline && (job.state === "saved" || job.state === "preparing") && (
        <div className={cn("mt-1.5 flex items-center gap-1", overdue ? "font-semibold text-risk" : "text-muted")}>
          <CalendarClock size={11} /> {t("tracker.board.deadline", { when: whenLabel(job.deadline) })}
        </div>
      )}
      {(job.nextActionAt || job.nextAction) && (
        <div className={cn("mt-1 flex items-center gap-1", isOverdue(job.nextActionAt) ? "font-semibold text-risk" : "text-lacivert")}>
          <CalendarClock size={11} className="shrink-0" />
          <span className="truncate">{job.nextAction || t("tracker.table.nextActionFallback")}</span>
          {job.nextActionAt && <span className="shrink-0">{whenLabel(job.nextActionAt)}</span>}
        </div>
      )}
      {job.hasNotes && <StickyNote size={11} className="mt-1 text-subtle" aria-label={t("tracker.board.hasNotes")} />}
    </div>
  );
}

const LANE_MIN = 180; // px, expanded lane minimum
const LANE_COLLAPSED = 40; // px, empty lane folded to a strip

/**
 * Kanban board; native HTML5 drag-and-drop between columns.
 * Lanes share the width equally (flex-1, min 180px). When all lanes expanded would not fit, empty lanes fold into a
 * narrow vertical strip (name + count); a folded lane opens while a tile is dragged over it or after a click.
 * Horizontal scroll only appears when even that does not fit (narrow windows).
 */
export function BoardView({ jobs, selectedId, onSelect, onMove }: Props) {
  const t = useT();
  const [over, setOver] = useState<string | null>(null);
  const [opened, setOpened] = useState<Set<string>>(new Set());
  const [width, setWidth] = useState(0);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setWidth(el.clientWidth));
    ro.observe(el);
    setWidth(el.clientWidth);
    return () => ro.disconnect();
  }, []);

  const short = width > 0 && width < boardStates.length * LANE_MIN + 16;
  return (
    <div ref={ref} className="flex min-h-0 flex-1 overflow-x-auto border-t border-grid px-2">
      {boardStates.map((st) => {
        const col = jobs.filter((j) => j.state === st);
        const folded = short && col.length === 0 && over !== st && !opened.has(st);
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
            style={folded ? { width: LANE_COLLAPSED } : { minWidth: LANE_MIN }}
            className={cn(
              "flex flex-col border-r border-grid last:border-r-0",
              folded ? "shrink-0 grow-0" : "min-w-0 flex-1 basis-0",
              over === st && "bg-accent-soft",
            )}
          >
            {folded ? (
              <button
                type="button"
                onClick={() => setOpened((o) => new Set(o).add(st))}
                title={t("tracker.board.openLaneTitle", { state: stateLabels[st] })}
                aria-label={t("tracker.board.openLaneAria", { state: stateLabels[st] })}
                className="flex h-full flex-col items-center gap-2 py-2.5 text-[13px] font-bold text-muted hover:bg-hover"
              >
                <span className="num font-normal">0</span>
                <span className="[writing-mode:vertical-rl]">{stateLabels[st]}</span>
              </button>
            ) : (
              <>
                <div className="flex items-baseline gap-2 border-b border-grid px-3 py-2.5">
                  <span className="truncate text-[13px] font-bold">{stateLabels[st]}</span>
                  <span className="num ml-auto text-[13px] text-muted">{col.length}</span>
                </div>
                <div className="scroll-thin flex min-h-[60px] flex-1 flex-col gap-1.5 overflow-y-auto p-2">
                  {st === boardStates[0] && jobs.length === 0 && (
                    <p className="px-1 py-1 text-[13px] text-muted">{t("tracker.board.empty")}</p>
                  )}
                  {col.map((j) => (
                    <Card key={j.id} job={j} selected={j.id === selectedId} onSelect={() => onSelect(j.id)} />
                  ))}
                </div>
              </>
            )}
          </div>
        );
      })}
    </div>
  );
}
