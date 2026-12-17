import { useCallback, useEffect, useMemo, useState } from "react";
import { Plus } from "lucide-react";
import { Tabs } from "../../components/ui/tabs";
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
        <div className={cn("flex shrink-0 items-center gap-3 px-6", headerClass)} style={dragStyle}>
          <h1 className="text-[24px] leading-none font-[750] tracking-tight">Programlar</h1>
          <div className="ml-4" style={noDragStyle}>
            <Tabs
              variant="inline"
              value={view}
              onChange={setView}
              items={[
                { id: "timeline", label: "Takvim" },
                { id: "list", label: "Liste" },
              ]}
            />
          </div>
          {error && <span className="text-[13px] text-risk selectable">{error}</span>}
          <div className="ml-auto" style={noDragStyle}>
            <Button size="sm" variant="primary" onClick={() => setAdding(true)}>
              <Plus size={13} /> Program ekle
            </Button>
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 border-t border-grid bg-paper px-6 py-1.5">
          <Select className="w-[160px]" value={type} onValueChange={setType} options={typeOptions} />
          <Checkbox checked={eligibleOnly} onChange={setEligibleOnly} label="Bana uygun" />
          <Checkbox checked={trackedOnly} onChange={setTrackedOnly} label="Takip ettiklerim" />
          {view === "timeline" && (
            <span className="ml-auto flex items-center gap-4 text-[12px] text-muted">
              <span className="flex items-center gap-1.5">
                <span aria-hidden className="h-2.5 w-5 rounded-xs bg-lacivert" /> Kesin tarih
              </span>
              <span className="flex items-center gap-1.5">
                <span aria-hidden className="hatch h-2.5 w-5 rounded-xs" /> Tahmini
              </span>
              <span className="flex items-center gap-1.5">
                <span aria-hidden className="h-2.5 w-5 rounded-xs bg-ok" /> Başvurular açık
              </span>
            </span>
          )}
        </div>
        <p className="max-w-[90ch] px-6 py-2 text-[12px] text-muted">
          Yıllık yetenek programlarının başvuru pencereleri yılda bir kez açılır. Çizgili çubuklar tahmindir (geçen yıl ya da tipik ay); kesin tarihi resmi duyurudan girince dolu çubuğa dönüşür.
        </p>
        {shown.length === 0 ? (
          <p className="px-6 py-8 text-[13px] text-muted">{items.length === 0 ? "Program listesi yükleniyor…" : "Bu filtrelerle program yok. Filtreleri kaldır ya da \"Program ekle\" ile kendin ekle."}</p>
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
