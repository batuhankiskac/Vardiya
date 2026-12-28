import { Bell, BellOff } from "lucide-react";
import { cn } from "../../lib/cn";
import { Badge } from "../../components/ui/badge";
import { t, useT } from "../../i18n";
import { typeLabel, type ProgramView } from "./api";
import { daysUntil, rangeLabel } from "./dates";
import { programState, programStatus } from "../../lib/vocab.generated";

export function StatusBadge({ it }: { it: ProgramView }) {
  const t = useT();
  if (it.tracking.status === programStatus.Open) return <Badge tone="success">{t("programs.status.open")}</Badge>;
  if (it.state === programState.Open) return <Badge tone="warning">{t("programs.status.maybeStarted")}</Badge>;
  if (it.state === programState.Upcoming) {
    const d = daysUntil(it.window.open);
    return <Badge tone="accent">{d !== null && d >= 0 ? t("programs.status.inDays", { count: d }) : t("programs.status.soon")}</Badge>;
  }
  if (it.state === programState.Closed) return <Badge tone="neutral">{t("programs.status.closed")}</Badge>;
  return <Badge tone="outline">{t("programs.status.noDate")}</Badge>;
}

export function EligibilityBadge({ it }: { it: ProgramView }) {
  const t = useT();
  const v = it.eligibility.verdict;
  const tone = v === "yes" ? "success" : v === "no" ? "danger" : "outline";
  const text = v === "yes" ? t("programs.eligibility.yes") : v === "no" ? t("programs.eligibility.no") : t("programs.eligibility.unknown");
  return (
    <Badge tone={tone} title={(it.eligibility.reasons ?? []).join("\n")}>
      {text}
    </Badge>
  );
}

/** The application window as text in the UI language. Call it during render. */
export function windowText(it: ProgramView): string {
  const r = rangeLabel(it.window.open, it.window.close);
  if (!r) return t("programs.window.unknown");
  return it.window.confidence === "verified" ? r : t("programs.window.estimated", { range: r });
}

export function ListView({ items, selectedId, onSelect }: { items: ProgramView[]; selectedId: number | null; onSelect: (id: number) => void }) {
  const t = useT();
  return (
    <div className="scroll-thin min-h-0 flex-1 overflow-auto border-t border-grid px-6 pb-6">
      {items.map((it) => (
        <button
          key={it.program.id}
          type="button"
          data-program-id={it.program.id}
          onClick={() => onSelect(it.program.id)}
          className={cn("flex w-full cursor-default items-center gap-3 border-b border-grid px-2 py-2 text-left text-[13px] hover:bg-hover", selectedId === it.program.id && "bg-selected")}
        >
          {it.tracking.tracked ? <Bell size={14} className="shrink-0 text-lacivert" aria-label={t("programs.list.tracked")} /> : <BellOff size={14} className="shrink-0 text-subtle" aria-label={t("programs.list.notTracked")} />}
          <span className="flex min-w-0 flex-1 gap-3 truncate">
            <span className="shrink-0 font-semibold">{it.program.company}</span>
            <span className="truncate text-muted">{it.program.name}</span>
          </span>
          <Badge tone="outline">{typeLabel(it.program.type)}</Badge>
          <span className="w-[170px] shrink-0 truncate text-right text-[12px] text-muted">{windowText(it)}</span>
          <StatusBadge it={it} />
          <EligibilityBadge it={it} />
        </button>
      ))}
    </div>
  );
}
