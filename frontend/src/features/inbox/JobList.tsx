import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { AlertCircle, CheckCircle2, Clock, Star } from "lucide-react";
import { model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { MatchEdge } from "../../components/MatchMeter";
import { cn } from "../../lib/cn";
import { fullDateTime, shortAge } from "../../lib/format";
import { countryLabel, extractionLabels } from "../../lib/labels";
import { FlagBadges } from "./FlagBadges";

const ROW = 58;

export interface JobListHandle {
  scrollToIndex: (i: number) => void;
}

interface Props {
  items: model.JobSummary[];
  total: number;
  selectedId: number | null;
  onSelect: (id: number) => void;
  onEndReached: () => void;
}

export function TypeBadge({ type }: { type: string }) {
  if (type === "internship") return <Badge tone="accent">Staj</Badge>;
  if (type === "new_grad") return <Badge tone="success">Yeni mezun</Badge>;
  return null;
}

/** Extraction status marker: nothing for "not extracted" to keep rows quiet. */
export function ExtractionMark({ status }: { status: string }) {
  const title = extractionLabels[status] ?? status;
  const icon =
    status === "done" ? (
      <CheckCircle2 size={12} className="text-success" />
    ) : status === "queued" ? (
      <Clock size={12} className="text-subtle" />
    ) : status === "failed" ? (
      <AlertCircle size={12} className="text-danger" />
    ) : null;
  return icon && (
    <span className="shrink-0" title={title}>
      {icon}
    </span>
  );
}

/** Fit marker: LLM score when ranked, quiet hints otherwise. */
export function MatchMark({ j }: { j: { matchStatus: string; matchScore: number; matchStale: boolean } }) {
  if (j.matchStatus === "ranked") {
    return (
      <span className={cn("num w-7 text-right text-[13px] font-bold", j.matchStale && "text-subtle")} title={j.matchStale ? "Profil değişti: yeniden eşleştir" : "Uygunluk puanı"}>
        {Math.round(j.matchScore)}
        {j.matchStale ? "↻" : ""}
      </span>
    );
  }
  if (j.matchStatus === "filtered_out") return <Badge tone="outline" title="Sert filtreler elendi">Elendi</Badge>;
  if (j.matchStatus === "prefiltered") return <Badge tone="outline" title="Ön elemeden geçti, henüz LLM ile puanlanmadı">Ön eleme</Badge>;
  return null;
}

export function RemoteBadge({ remote }: { remote: string }) {
  if (remote === "remote") return <Badge tone="neutral">Uzaktan</Badge>;
  if (remote === "hybrid") return <Badge tone="outline">Hibrit</Badge>;
  return null;
}

/** Location line: board text, falling back to city/country. */
export function placeText(j: { locationText: string; city: string; country: string }): string {
  return j.locationText || [j.city, countryLabel(j.country)].filter(Boolean).join(", ");
}

export const JobList = forwardRef<JobListHandle, Props>(function JobList(
  { items, total, selectedId, onSelect, onEndReached },
  ref,
) {
  const parentRef = useRef<HTMLDivElement>(null);
  const virtualizer = useVirtualizer({
    count: items.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => ROW,
    overscan: 12,
  });

  useImperativeHandle(ref, () => ({
    scrollToIndex: (i: number) => virtualizer.scrollToIndex(i, { align: "auto" }),
  }));

  const virtualItems = virtualizer.getVirtualItems();
  const last = virtualItems[virtualItems.length - 1];
  useEffect(() => {
    if (last && last.index >= items.length - 20 && items.length < total) onEndReached();
  }, [last?.index, items.length, total, onEndReached]);

  return (
    <div ref={parentRef} className="scroll-thin min-h-0 flex-1 overflow-auto" role="listbox" aria-label="İlanlar">
      <div style={{ height: virtualizer.getTotalSize(), position: "relative" }}>
        {virtualItems.map((v) => {
          const j = items[v.index];
          const selected = j.id === selectedId;
          return (
            <div
              key={j.id}
              role="option"
              aria-selected={selected}
              data-index={v.index}
              onMouseDown={() => onSelect(j.id)}
              className={cn(
                "absolute left-0 flex w-full flex-col justify-center gap-0.5 border-b border-grid pr-3 pl-4",
                selected ? "bg-selected" : "hover:bg-hover",
                j.closed && "opacity-55",
                j.matchStatus === "filtered_out" && "opacity-60",
              )}
              style={{ top: v.start, height: ROW }}
            >
              <MatchEdge score={j.matchScore} scored={j.matchStatus === "ranked"} stale={j.matchStale} />
              <div className="flex min-w-0 items-center gap-1.5">
                {j.userState === "saved" && <Star size={12} className="shrink-0 fill-lacivert text-lacivert" aria-label="Kaydedildi" />}
                <span className="truncate text-[13px] font-semibold">{j.title}</span>
                <ExtractionMark status={j.extractionStatus} />
              </div>
              <div className="flex min-w-0 items-center gap-3 text-[12px] text-muted">
                <span className="max-w-[45%] shrink-0 truncate text-ink">{j.company}</span>
                <span className="min-w-0 flex-1 truncate">{placeText(j)}</span>
                <span className="flex shrink-0 items-center gap-1 pl-1">
                  <FlagBadges codes={j.flags} compact />
                  <MatchMark j={j} />
                  <TypeBadge type={j.employmentType} />
                  <RemoteBadge remote={j.remote} />
                  {j.closed && <Badge tone="danger">Kapandı</Badge>}
                  <span className="w-[44px] text-right text-[12px] whitespace-nowrap text-subtle" title={fullDateTime(j.postedAt || j.firstSeenAt)}>
                    {shortAge(j.postedAt || j.firstSeenAt)}
                  </span>
                </span>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
});
