import { useCallback, useEffect, useState } from "react";
import { X } from "lucide-react";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { cn } from "../../lib/cn";
import { errText } from "../../lib/errors";
import { dragStyle, headerClass, isMac, noDragStyle } from "../../lib/platform";
import { openExternal } from "../inbox/JobDetail";
import { JobService, TrackerService, type DeadlineGroups, type TrackedJob, type WeeklySummary } from "./api";
import { BoardView } from "./BoardView";
import { DeadlinesView } from "./DeadlinesView";
import { TableView } from "./TableView";
import { TrackingBox } from "./TrackingBox";
import { WeeklyCard } from "./WeeklyCard";

type View = "board" | "table" | "deadlines";
const views: Array<{ id: View; label: string }> = [
  { id: "board", label: "Pano" },
  { id: "table", label: "Tablo" },
  { id: "deadlines", label: "Son tarihler" },
];

/** Takip: kanban / table / deadlines over the user's tracked jobs. */
export function TrackerPage({ active }: { active: boolean }) {
  const [view, setView] = useState<View>("board");
  const [jobs, setJobs] = useState<TrackedJob[]>([]);
  const [deadlines, setDeadlines] = useState<DeadlineGroups | null>(null);
  const [summary, setSummary] = useState<WeeklySummary | null>(null);
  const [selected, setSelected] = useState<number | null>(null);
  const [error, setError] = useState("");

  const reload = useCallback(() => {
    Promise.all([TrackerService.ListTracked(), TrackerService.Deadlines(), TrackerService.WeeklySummary()])
      .then(([j, d, w]) => {
        setJobs(j ?? []);
        setDeadlines(d);
        setSummary(w);
        setError("");
      })
      .catch((e) => setError(errText(e)));
  }, []);

  // The screen stays mounted; refresh whenever it becomes visible again.
  useEffect(() => {
    if (active) reload();
  }, [active, reload]);

  const move = (id: number, state: string) => {
    // Optimistic: the card jumps at once, reload reconciles (or reverts on error).
    setJobs((js) => js.map((j) => (j.id === id ? { ...j, state: state as TrackedJob["state"] } : j)));
    JobService.SetUserState(id, state as never)
      .catch((e) => setError(errText(e)))
      .finally(reload);
  };

  const job = jobs.find((j) => j.id === selected) ?? null;
  const boardJobs = jobs.filter((j) => j.state !== ("new" as string));

  return (
    <div className="flex min-w-0 flex-1">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className={cn("flex shrink-0 items-center gap-3 px-4", headerClass)} style={dragStyle}>
          <h1 className="text-[24px] leading-none font-[750] tracking-tight">Takip</h1>
          <div className="flex gap-1" style={noDragStyle}>
            {views.map((v) => (
              <Button key={v.id} size="sm" variant="ghost" active={view === v.id} onClick={() => setView(v.id)}>
                {v.label}
              </Button>
            ))}
          </div>
          {error && <span className="text-[12px] text-danger">{error}</span>}
        </div>
        <div className="px-4 pb-3">
          <WeeklyCard summary={summary} />
        </div>
        {view === "board" && <BoardView jobs={boardJobs} selectedId={selected} onSelect={setSelected} onMove={move} />}
        {view === "table" && <TableView jobs={boardJobs} selectedId={selected} onSelect={setSelected} />}
        {view === "deadlines" && <DeadlinesView data={deadlines} onSelect={setSelected} />}
      </div>
      {job && (
        <aside className="flex w-[340px] shrink-0 flex-col border-l border-border bg-panel">
          <div className={cn("flex shrink-0 items-start gap-2 px-4 pb-2", isMac ? "min-h-12 pt-3" : "min-h-10 pt-2")} style={dragStyle}>
            <div className="min-w-0 flex-1" style={noDragStyle}>
              <div className="truncate text-[12px] text-muted">{job.company}</div>
              <div className="text-[14px] leading-snug font-semibold">{job.title}</div>
            </div>
            <Button size="icon" variant="ghost" style={noDragStyle} onClick={() => setSelected(null)} title="Kapat">
              <X size={14} />
            </Button>
          </div>
          <ScrollArea className="flex-1">
            <div className="space-y-3 px-4 pt-3 pb-6">
              <Button size="sm" variant="outline" onClick={() => openExternal(job.url)}>
                İlana git
              </Button>
              <TrackingBox jobId={job.id} full onChanged={reload} />
            </div>
          </ScrollArea>
        </aside>
      )}
    </div>
  );
}
