import { forwardRef, useEffect, useImperativeHandle, useRef } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { AlertCircle, CheckCircle2, Clock, Star } from "lucide-react";
import { model } from "../../lib/api";
import { Badge } from "../../components/ui/badge";
import { MatchEdge } from "../../components/MatchMeter";
import { cn } from "../../lib/cn";
import { fullDateTime, postedIso, shortAge } from "../../lib/format";
import { countryLabel, extractionLabels } from "../../lib/labels";
import { FlagBadges } from "./FlagBadges";
import { useT } from "../../i18n";

const ROW = 58;

export interface JobListHandle {
  scrollToIndex: (i: number) => void;
  /** Takes the focus, but not from the search box: screen readers then say the chosen row. */
  focus: () => void;
}

interface Props {
  items: model.JobSummary[];
  total: number;
  selectedId: number | null;
  onSelect: (id: number) => void;
  onEndReached: () => void;
}

function TypeBadge({ type }: { type: string }) {
  const t = useT();
  if (type === "internship") return <Badge tone="accent">{t("inbox.list.internship")}</Badge>;
  if (type === "new_grad") return <Badge tone="success">{t("inbox.list.newGrad")}</Badge>;
  return null;
}

/** Extraction status marker: nothing for "not extracted" to keep rows quiet. */
function ExtractionMark({ status }: { status: string }) {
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

/** Fit marker: LLM score when ranked, the approximate fit or a quiet hint otherwise. */
function MatchMark({ j }: { j: { matchStatus: string; matchScore: number; matchLocal: number; matchStale: boolean } }) {
  const t = useT();
  if (j.matchStatus === "ranked") {
    return (
      <span className={cn("num w-7 text-right text-[13px] font-bold", j.matchStale && "text-subtle")} title={j.matchStale ? t("inbox.list.stale") : t("inbox.list.score")}>
        {Math.round(j.matchScore)}
        {j.matchStale ? "↻" : ""}
      </span>
    );
  }
  if (j.matchStatus === "filtered_out") return <Badge tone="outline" title={t("inbox.list.filteredOutTitle")}>{t("inbox.list.filteredOut")}</Badge>;
  if (j.matchLocal > 0) {
    return (
      <span className="num w-7 text-right text-[13px] text-muted" title={t("inbox.list.approxTitle")}>
        ~{j.matchLocal}
      </span>
    );
  }
  if (j.matchStatus === "prefiltered") return <Badge tone="outline" title={t("inbox.list.prefilteredTitle")}>{t("inbox.list.prefiltered")}</Badge>;
  return null;
}

function RemoteBadge({ remote }: { remote: string }) {
  const t = useT();
  if (remote === "remote") return <Badge tone="neutral">{t("inbox.list.remote")}</Badge>;
  if (remote === "hybrid") return <Badge tone="outline">{t("inbox.list.hybrid")}</Badge>;
  return null;
}

/** Location line: the city the user corrected, else the board text, else city/country. */
export function placeText(j: { locationText: string; city: string; country: string; fieldSrc?: Record<string, string | undefined> | null }): string {
  const text = j.city && j.fieldSrc?.city === "user" ? "" : j.locationText; // the list gets no text then
  return text || [j.city, countryLabel(j.country)].filter(Boolean).join(", ");
}

export const JobList = forwardRef<JobListHandle, Props>(function JobList(
  { items, total, selectedId, onSelect, onEndReached },
  ref,
) {
  const t = useT();
  const parentRef = useRef<HTMLDivElement>(null);
  const virtualizer = useVirtualizer({
    count: items.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => ROW,
    overscan: 12,
  });

  useImperativeHandle(ref, () => ({
    scrollToIndex: (i: number) => virtualizer.scrollToIndex(i, { align: "auto" }),
    focus: () => {
      if (!document.activeElement?.matches("input, textarea, select")) parentRef.current?.focus({ preventScroll: true });
    },
  }));

  const virtualItems = virtualizer.getVirtualItems();
  const chosen = virtualItems.find((v) => items[v.index]?.id === selectedId);
  const last = virtualItems[virtualItems.length - 1];
  useEffect(() => {
    if (last && last.index >= items.length - 20 && items.length < total) onEndReached();
  }, [last?.index, items.length, total, onEndReached]);

  return (
    <div ref={parentRef} 
      // The chosen row shows where the focus is.
      className="scroll-thin min-h-0 flex-1 overflow-auto focus-visible:shadow-none focus-visible:outline-none"
      role="listbox"
      tabIndex={0}
      aria-label={t("inbox.list.aria")}
      aria-activedescendant={chosen ? `job-option-${selectedId}` : undefined}
    >
      <div style={{ height: virtualizer.getTotalSize(), position: "relative" }}>
        {virtualItems.map((v) => {
          const j = items[v.index];
          const selected = j.id === selectedId;
          const dim = j.closed || j.matchStatus === "filtered_out"; // muted, not faded: it stays readable
          return (
            <div
              key={j.id}
              id={`job-option-${j.id}`}
              role="option"
              aria-setsize={total}
              aria-posinset={v.index + 1}
              aria-selected={selected}
              data-index={v.index}
              onMouseDown={() => onSelect(j.id)}
              className={cn(
                "absolute left-0 flex w-full flex-col justify-center gap-0.5 border-b border-grid pr-3 pl-4",
                selected ? "bg-selected" : "hover:bg-hover",
              )}
              style={{ top: v.start, height: ROW }}
            >
              <MatchEdge
                score={j.matchStatus === "ranked" ? j.matchScore : j.matchLocal}
                scored={j.matchStatus === "ranked" || j.matchLocal > 0}
                stale={j.matchStale}
                approx={j.matchStatus !== "ranked"}
              />
              <div className="flex min-w-0 items-center gap-1.5">
                {j.userState === "saved" && <Star size={12} className="shrink-0 fill-lacivert text-lacivert" aria-label={t("common.saved")} />}
                <span className={cn("truncate text-[13px] font-semibold", dim && "text-muted")}>{j.title}</span>
                <ExtractionMark status={j.extractionStatus} />
              </div>
              <div className="flex min-w-0 items-center gap-3 text-[12px] text-muted">
                <span className={cn("max-w-[45%] shrink-0 truncate", !dim && "text-ink")}>{j.company}</span>
                <span className="min-w-0 flex-1 truncate">{placeText(j)}</span>
                <span className="flex shrink-0 items-center gap-1 pl-1">
                  <FlagBadges codes={j.flags} compact />
                  <MatchMark j={j} />
                  <TypeBadge type={j.employmentType} />
                  <RemoteBadge remote={j.remote} />
                  {j.closed && <Badge tone="danger">{t("inbox.list.closed")}</Badge>}
                  <span className="w-[44px] text-right text-[12px] whitespace-nowrap text-muted" title={fullDateTime(postedIso(j.postedAt) || j.firstSeenAt)}>
                    {shortAge(postedIso(j.postedAt) || j.firstSeenAt)}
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
