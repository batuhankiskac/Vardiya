import { Bell, BellOff } from "lucide-react";
import { cn } from "../../lib/cn";
import { Badge } from "../../components/ui/badge";
import { typeLabels, type ProgramView } from "./api";
import { daysUntil, rangeLabel } from "./dates";

export function StatusBadge({ it }: { it: ProgramView }) {
  if (it.tracking.status === "open") return <Badge tone="success">Başvurular açık</Badge>;
  if (it.state === "open") return <Badge tone="warning">Dönem başlamış olabilir</Badge>;
  if (it.state === "upcoming") {
    const d = daysUntil(it.window.open);
    return <Badge tone="accent">{d !== null && d >= 0 ? `${d} gün sonra` : "Yaklaşıyor"}</Badge>;
  }
  if (it.state === "closed") return <Badge tone="neutral">Kapandı</Badge>;
  return <Badge tone="outline">Tarih yok</Badge>;
}

export function EligibilityBadge({ it }: { it: ProgramView }) {
  const v = it.eligibility.verdict;
  const tone = v === "yes" ? "success" : v === "no" ? "danger" : "outline";
  const text = v === "yes" ? "Uygun" : v === "no" ? "Uygun değil" : "Belirsiz";
  return (
    <Badge tone={tone} title={(it.eligibility.reasons ?? []).join("\n")}>
      {text}
    </Badge>
  );
}

export function windowText(it: ProgramView): string {
  const r = rangeLabel(it.window.open, it.window.close);
  if (!r) return "Tarih bilinmiyor";
  return it.window.confidence === "verified" ? r : `${r} (tahmini)`;
}

export function ListView({ items, selectedId, onSelect }: { items: ProgramView[]; selectedId: number | null; onSelect: (id: number) => void }) {
  return (
    <div className="min-h-0 flex-1 overflow-auto px-4 pb-4">
      {items.map((it) => (
        <button
          key={it.program.id}
          type="button"
          onClick={() => onSelect(it.program.id)}
          className={cn("flex w-full cursor-default items-center gap-3 rounded-md px-2 py-1.5 text-left text-[13px] hover:bg-hover", selectedId === it.program.id && "bg-selected")}
        >
          {it.tracking.tracked ? <Bell size={14} className="shrink-0 text-accent" /> : <BellOff size={14} className="shrink-0 text-subtle" />}
          <span className="min-w-0 flex-1 truncate">
            <span className="font-medium">{it.program.company}</span>
            <span className="text-muted"> · {it.program.name}</span>
          </span>
          <Badge tone="outline">{typeLabels[it.program.type] ?? it.program.type}</Badge>
          <span className="w-[170px] shrink-0 truncate text-right text-[12px] text-muted tabular-nums">{windowText(it)}</span>
          <StatusBadge it={it} />
          <EligibilityBadge it={it} />
        </button>
      ))}
    </div>
  );
}
