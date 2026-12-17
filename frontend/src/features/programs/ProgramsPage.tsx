import { useCallback, useEffect, useMemo, useState } from "react";
import { Plus } from "lucide-react";
import { Button } from "../../components/ui/button";
import { Checkbox } from "../../components/ui/checkbox";
import { Select } from "../../components/ui/select";
import { cn } from "../../lib/cn";
import { errText } from "../../lib/errors";
import { dragStyle, headerClass, noDragStyle } from "../../lib/platform";
import { ProgramsService, typeLabels, type ProgramView } from "./api";
import { AddDialog } from "./AddDialog";
import { ListView } from "./ListView";
import { ProgramDetail } from "./ProgramDetail";
import { TimelineView } from "./TimelineView";

type View = "timeline" | "list";

const typeOptions = [{ value: "", label: "Tüm türler" }, ...Object.entries(typeLabels).map(([value, label]) => ({ value, label }))];

/** Soonest first: open now, then upcoming by date, then unknown dates last. */
function sortKey(it: ProgramView): string {
  const rank = it.state === "open" ? "0" : it.state === "upcoming" ? "1" : it.state === "closed" ? "2" : "3";
  return `${rank}${it.window.open || it.window.close || "9999"}${it.program.company}`;
}

/** Programlar: seasonal talent programs with a year timeline, list, filters and tracking. */
export function ProgramsPage({ active }: { active: boolean }) {
  const [view, setView] = useState<View>("timeline");
  const [items, setItems] = useState<ProgramView[]>([]);
  const [type, setType] = useState("");
  const [eligibleOnly, setEligibleOnly] = useState(false);
  const [trackedOnly, setTrackedOnly] = useState(false);
  const [selected, setSelected] = useState<number | null>(null);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState("");

  const reload = useCallback(() => {
    ProgramsService.List()
      .then((l) => {
        setItems(l ?? []);
        setError("");
      })
      .catch((e) => setError(errText(e)));
  }, []);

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
        <div className={cn("flex shrink-0 items-center gap-3 px-4", headerClass)} style={dragStyle}>
          <h1 className="text-[24px] leading-none font-[750] tracking-tight">Programlar</h1>
          <div className="flex gap-1" style={noDragStyle}>
            <Button size="sm" variant="ghost" active={view === "timeline"} onClick={() => setView("timeline")}>
              Takvim
            </Button>
            <Button size="sm" variant="ghost" active={view === "list"} onClick={() => setView("list")}>
              Liste
            </Button>
          </div>
          <div className="flex items-center gap-3" style={noDragStyle}>
            <Select className="w-[150px]" value={type} onValueChange={setType} options={typeOptions} />
            <Checkbox checked={eligibleOnly} onChange={setEligibleOnly} label="Bana uygun" />
            <Checkbox checked={trackedOnly} onChange={setTrackedOnly} label="Takip ettiklerim" />
          </div>
          <div className="ml-auto" style={noDragStyle}>
            <Button size="sm" variant="outline" onClick={() => setAdding(true)}>
              <Plus size={13} /> Program ekle
            </Button>
          </div>
          {error && <span className="text-[12px] text-danger">{error}</span>}
        </div>
        <p className="px-4 pb-2 text-[12px] text-muted">
          Yıllık yetenek programlarının başvuru pencereleri yılda bir kez açılır. Çizgili çubuklar tahmindir (geçen yıl ya da tipik ay); kesin tarihi resmi duyurudan girince dolu çubuğa dönüşür.
        </p>
        {shown.length === 0 ? (
          <p className="py-8 text-center text-[13px] text-subtle">{items.length === 0 ? "Program listesi yükleniyor…" : "Bu filtrelerle program yok."}</p>
        ) : view === "timeline" ? (
          <TimelineView items={shown} selectedId={selected} onSelect={setSelected} />
        ) : (
          <ListView items={shown} selectedId={selected} onSelect={setSelected} />
        )}
      </div>
      {current && <ProgramDetail it={current} onClose={() => setSelected(null)} onChanged={reload} />}
      <AddDialog
        open={adding}
        onClose={() => setAdding(false)}
        onAdded={(id) => {
          reload();
          setSelected(id);
        }}
      />
    </div>
  );
}
