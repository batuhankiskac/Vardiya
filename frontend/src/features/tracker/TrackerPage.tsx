import { useCallback, useEffect, useState, useRef } from "react";
import { Download, ExternalLink, Loader2, X } from "lucide-react";
import { Tabs } from "../../components/ui/tabs";
import { Button } from "../../components/ui/button";
import { topDialog } from "../../components/ui/dialog";
import { isTyping } from "../../lib/dom";
import { ScrollArea } from "../../components/ui/scroll-area";
import { cn } from "../../lib/cn";
import { emitCommand } from "../../lib/commands";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { useReturn } from "../../lib/useReturn";
import { dragStyle, headerClass, isMac, noDragStyle } from "../../lib/platform";
import { openExternal } from "../../lib/openExternal";
import { useT } from "../../i18n";
import { JobService, TrackerService, type CalendarExport, type DeadlineGroups, type TrackedJob, type WeeklySummary } from "./api";
import { BoardView } from "./BoardView";
import { DeadlinesView } from "./DeadlinesView";
import { EmailResponsesPanel } from "./EmailResponsesPanel";
import { TableView } from "./TableView";
import { CHANGED, TrackingBox } from "./TrackingBox";
import { WeeklyCard } from "./WeeklyCard";

type View = "board" | "table" | "deadlines";

/** Tracker: kanban / table / deadlines over the user's tracked jobs. */
export function TrackerPage({ active }: { active: boolean }) {
  const t = useT();
  const views: Array<{ id: View; label: string }> = [
    { id: "board", label: t("tracker.views.board") },
    { id: "table", label: t("tracker.views.table") },
    { id: "deadlines", label: t("tracker.views.deadlines") },
  ];
  const [view, setView] = useState<View>("board");
  const [jobs, setJobs] = useState<TrackedJob[]>([]);
  const [deadlines, setDeadlines] = useState<DeadlineGroups | null>(null);
  const [summary, setSummary] = useState<WeeklySummary | null>(null);
  const [selected, setSelected] = useState<number | null>(null);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState(""); // of an action: a reload does not take it away
  const [exporting, setExporting] = useState(false);
  const [calendarMsg, setCalendarMsg] = useState("");

  // An answer asked for before a card was moved would put it back.
  const req = useLatestRequest();

  const reload = useCallback(() => {
    const isLatest = req.begin();
    return Promise.all([TrackerService.ListTracked(), TrackerService.Deadlines(), TrackerService.WeeklySummary()])
      .then(([j, d, w]) => {
        if (!isLatest()) return;
        setJobs(j ?? []);
        setDeadlines(d);
        setSummary(w);
        setLoadError("");
      })
      .catch((e) => isLatest() && setLoadError(errText(e)));
  }, [req]);

  // The screen stays mounted; refresh whenever it becomes visible again.
  // While a moved card is being saved, the answer would still have it in its old place.
  const moving = useRef(0);
  useReturn(active, () => moving.current === 0 && reload());
  useEffect(() => {
    if (active) setError("");
  }, [active]);

  const exportCalendar = () => {
    setExporting(true);
    setCalendarMsg("");
    setError("");
    TrackerService.ExportCalendar()
      .then((r: CalendarExport) => {
        setCalendarMsg(r.path ? t("tracker.calendar.saved", { path: r.path, count: r.events }) : t("tracker.calendar.cancelled"));
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setExporting(false));
  };

  const changed = () => {
    emitCommand("saved-searches-changed"); // views can filter by state
    return moving.current === 0 ? reload() : Promise.resolve(); // the last move reloads
  };

  const moves = useRef(new Map<number, Promise<unknown>>()); // of a card, one after the other
  const move = (id: number, state: string) => {
    // Optimistic: the card jumps at once, reload reconciles (or reverts on error).
    req.invalidate();
    setJobs((js) => js.map((j) => (j.id === id ? { ...j, state: state as TrackedJob["state"] } : j)));
    setError("");
    moving.current++;
    const mine = (moves.current.get(id) ?? Promise.resolve())
      .then(() => JobService.SetUserState(id, state as never))
      .then(
        () => window.dispatchEvent(new CustomEvent(CHANGED, { detail: id })), // the open panel
        (e) => setError(errText(e)),
      )
      .then(() => {
        moving.current--;
        if (moves.current.get(id) === mine) moves.current.delete(id);
        void changed();
      });
    moves.current.set(id, mine);
  };

  // The panel gives the keyboard focus back to the card it was opened from.
  const opener = useRef<HTMLElement | null>(null);
  const select = (id: number | null) => {
    if (id !== null) opener.current = document.activeElement as HTMLElement | null;
    setSelected(id);
    if (id !== null) return;
    // A card whose job changed its state is a new one in another column.
    const card = opener.current?.isConnected ? opener.current : document.querySelector<HTMLElement>(`main [data-job-id="${selected}"]`);
    card?.focus();
  };
  useEffect(() => {
    if (!active || selected === null) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented || topDialog() || isTyping(e)) return;
      select(null);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [active, selected]);

  const job = jobs.find((j) => j.id === selected) ?? null;
  const boardJobs = jobs.filter((j) => j.state !== ("new" as string));

  return (
    <div className="flex min-w-0 flex-1">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className={cn("flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 px-6", headerClass)} style={dragStyle}>
          <h1 className="text-[24px] leading-none font-[750] tracking-tight">{t("tracker.title")}</h1>
          <div className="ml-4" style={noDragStyle}>
            <Tabs variant="inline" items={views} value={view} onChange={setView} />
          </div>
          {(error || loadError) && <span className="text-[13px] text-risk selectable">{error || loadError}</span>}
          <div className="ml-auto flex items-center gap-2" style={noDragStyle}>
            {calendarMsg && (
              <span className="max-w-[280px] truncate text-[12px] text-muted" title={calendarMsg}>
                {calendarMsg}
              </span>
            )}
            <Button size="sm" variant="outline" disabled={exporting} onClick={exportCalendar}>
              {exporting ? <Loader2 size={12} className="animate-spin" /> : <Download size={12} />}
              {t("tracker.calendar.export")}
            </Button>
          </div>
        </div>
        <div className="border-y border-grid bg-paper px-6 py-1.5">
          <WeeklyCard summary={summary} />
        </div>
        <EmailResponsesPanel active={active} onUpdated={changed} />
        {view === "board" && <BoardView jobs={boardJobs} selectedId={selected} onSelect={select} onMove={move} />}
        {view === "table" && <TableView jobs={boardJobs} selectedId={selected} onSelect={select} />}
        {view === "deadlines" && <DeadlinesView data={deadlines} onSelect={select} />}
      </div>
      {job && (
        <aside className="flex w-[340px] shrink-0 flex-col border-l border-grid bg-sheet">
          <div className={cn("flex shrink-0 items-start gap-2 px-4 pb-2", isMac ? "min-h-12 pt-3" : "min-h-10 pt-2")} style={dragStyle}>
            <div className="min-w-0 flex-1" style={noDragStyle}>
              <div className="truncate text-[13px] font-semibold">{job.company}</div>
              <div className="text-[18px] leading-snug font-bold">{job.title}</div>
            </div>
            <Button size="icon" variant="ghost" style={noDragStyle} onClick={() => select(null)} title={t("common.close")} aria-label={t("common.close")}>
              <X size={14} />
            </Button>
          </div>
          <ScrollArea className="flex-1">
            <div className="space-y-3 px-4 pt-3 pb-6">
              <Button size="sm" variant="outline" onClick={() => openExternal(job.url)}>
                <ExternalLink size={12} />
                {t("tracker.openJob")}
              </Button>
              <TrackingBox key={job.id} jobId={job.id} state={job.state} full onChanged={changed} />
            </div>
          </ScrollArea>
        </aside>
      )}
    </div>
  );
}
