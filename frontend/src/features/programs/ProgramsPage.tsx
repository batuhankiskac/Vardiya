import { useCallback, useEffect, useMemo, useState } from "react";
import { Plus } from "lucide-react";
import { Tabs } from "../../components/ui/tabs";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { Select } from "../../components/ui/select";
import { cn } from "../../lib/cn";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { useT } from "../../i18n";
import { ProgramsService, programTypes, typeLabel, type ProgramView } from "./api";
import { programState } from "../../lib/vocab.generated";
import { AddDialog } from "./AddDialog";
import { ListView } from "./ListView";
import { ProgramDetail } from "./ProgramDetail";
import { TimelineView } from "./TimelineView";

type View = "timeline" | "list";

/** Soonest first: open now, then upcoming by date, then unknown dates last. The rank order itself is UI policy (Go declares no state order); the compared values are the generated programs.State constants. */
function sortKey(it: ProgramView): string {
  const rank = it.state === programState.Open ? "0" : it.state === programState.Upcoming ? "1" : it.state === programState.Closed ? "2" : "3";
  return `${rank}${it.window.open || it.window.close || "9999"}${it.program.company}`;
}

/** Programlar: seasonal talent programs with a year timeline, list, filters and tracking. */
export function ProgramsPage({ active }: { active: boolean }) {
  const t = useT();
  const typeOptions = [{ value: "", label: t("programs.filter.allTypes") }, ...programTypes.map((value) => ({ value, label: typeLabel(value) }))];
  const [view, setView] = useState<View>("timeline");
  const [items, setItems] = useState<ProgramView[]>([]);
  const [type, setType] = useState("");
  const [eligibleOnly, setEligibleOnly] = useState(false);
  const [trackedOnly, setTrackedOnly] = useState(false);
  const [selected, setSelected] = useState<number | null>(null);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState("");

  const req = useLatestRequest();
  const reload = useCallback(() => {
    const isLatest = req.begin();
    ProgramsService.List()
      .then((l) => {
        if (!isLatest()) return;
        setItems(l ?? []);
        setError("");
      })
      .catch((e) => isLatest() && setError(errText(e)));
  }, [req]);

  // The screen stays mounted; refresh whenever it becomes visible again.
  useEffect(() => {
    if (active) reload();
  }, [active, reload]);

  const shown = useMemo(
    () =>
      items
        .filter((it) => (!type || it.program.type === type) && (!eligibleOnly || it.eligibility.verdict !== "no") && (!trackedOnly || it.tracking.tracked))
        .sort((a, b) => sortKey(a).localeCompare(sortKey(b))),
    [items, type, eligibleOnly, trackedOnly],
  );
  const current = items.find((i) => i.program.id === selected) ?? null;

  return (
    <div className="flex min-w-0 flex-1">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className={cn("flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 px-6", headerClass)} style={dragStyle}>
          <h1 className="text-[24px] leading-none font-[750] tracking-tight">{t("programs.title")}</h1>
          <div className="ml-4" style={noDragStyle}>
            <Tabs
              variant="inline"
              value={view}
              onChange={setView}
              items={[
                { id: "timeline", label: t("programs.view.timeline") },
                { id: "list", label: t("programs.view.list") },
              ]}
            />
          </div>
          {error && <span className="text-[13px] text-risk selectable">{error}</span>}
          <div className="ml-auto" style={noDragStyle}>
            <Button size="sm" variant="primary" onClick={() => setAdding(true)}>
              <Plus size={13} /> {t("programs.add.title")}
            </Button>
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 border-t border-grid bg-paper px-6 py-1.5">
          <Select aria-label={t("common.kind")} className="w-[160px]" value={type} onValueChange={setType} options={typeOptions} />
          <Checkbox checked={eligibleOnly} onChange={setEligibleOnly} label={t("programs.filter.eligible")} />
          <Checkbox checked={trackedOnly} onChange={setTrackedOnly} label={t("programs.filter.tracked")} />
          {view === "timeline" && (
            <span className="ml-auto flex items-center gap-4 text-[12px] text-muted">
              <span className="flex items-center gap-1.5">
                <span aria-hidden className="h-2.5 w-5 rounded-xs bg-lacivert" /> {t("programs.legend.verified")}
              </span>
              <span className="flex items-center gap-1.5">
                <span aria-hidden className="hatch h-2.5 w-5 rounded-xs" /> {t("programs.legend.estimated")}
              </span>
              <span className="flex items-center gap-1.5">
                <span aria-hidden className="h-2.5 w-5 rounded-xs bg-ok" /> {t("programs.legend.open")}
              </span>
            </span>
          )}
        </div>
        <p className="max-w-[90ch] px-6 py-2 text-[12px] text-muted">
          {t("programs.note")}
        </p>
        {shown.length === 0 ? (
          <p className="px-6 py-8 text-[13px] text-muted">{items.length > 0 ? t("programs.noMatch") : !error && t("programs.loading")}</p>
        ) : view === "timeline" ? (
          <TimelineView items={shown} selectedId={selected} onSelect={setSelected} />
        ) : (
          <ListView items={shown} selectedId={selected} onSelect={setSelected} />
        )}
      </div>
      {current && (
        <ProgramDetail
          key={current.program.id}
          it={current}
          // A deletion that ends late must not close the panel of another programme.
          onClose={(deleted) => {
            const id = current.program.id;
            setSelected((s) => (s === id ? null : s));
            // Back to the row; without this a keyboard user starts at the top again.
            // The row of a deleted programme is about to go: take the one beside it.
            requestAnimationFrame(() => {
              if (document.activeElement && document.activeElement !== document.body) return;
              const rows = [...document.querySelectorAll<HTMLElement>("[data-program-id]")];
              const at = rows.findIndex((r) => r.dataset.programId === String(id));
              (at < 0 ? rows[0] : deleted ? (rows[at + 1] ?? rows[at - 1]) : rows[at])?.focus();
            });
          }}
          onChanged={reload}
        />
      )}
      <AddDialog
        open={adding}
        onClose={() => setAdding(false)}
        onLate={reload}
        onAdded={(id) => {
          reload();
          setSelected(id);
        }}
      />
    </div>
  );
}
