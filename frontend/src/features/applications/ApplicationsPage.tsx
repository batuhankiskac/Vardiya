import { useCallback, useEffect, useState } from "react";
import { FileText, Loader2 } from "lucide-react";
import { ApplyService, SystemService, model } from "../../lib/api";
import { Badge, type BadgeTone } from "../../components/ui/badge";
import { ScrollArea } from "../../components/ui/scroll-area";
import { dragStyle, headerClass } from "../../lib/platform";
import { errText } from "../../lib/errors";
import { formatDate, relativeTime } from "../../lib/format";
import { cn } from "../../lib/cn";
import { PackageScreen } from "./PackageScreen";

const statusTone: Record<string, BadgeTone> = { draft: "neutral", ready: "accent", applied: "success" };
const statusLabel: Record<string, string> = { draft: "Taslak", ready: "Hazır", applied: "Başvuruldu" };

interface Props {
  /** Job whose package is open (null = the list). */
  jobId: number | null;
  active: boolean;
  onOpen: (jobId: number | null) => void;
  onOpenProfile: () => void;
  onOpenSettings: () => void;
  /** A package or job state changed: the inbox should refetch. */
  onChanged: () => void;
}

export function ApplicationsPage({ jobId, active, onOpen, onOpenProfile, onOpenSettings, onChanged }: Props) {
  const [rows, setRows] = useState<model.ApplicationSummary[] | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(() => {
    ApplyService.List()
      .then((r) => {
        setRows(r ?? []);
        setError("");
      })
      .catch((e) => setError(errText(e)));
  }, []);
  useEffect(() => {
    if (active && jobId == null) load();
  }, [active, jobId, load]);

  if (jobId != null) {
    return (
      <PackageScreen
        key={jobId}
        jobId={jobId}
        onBack={() => onOpen(null)}
        onOpenProfile={onOpenProfile}
        onOpenSettings={onOpenSettings}
        onChanged={() => {
          load();
          onChanged();
        }}
      />
    );
  }

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center gap-2 px-4", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">Başvurular</h1>
        {rows && <span className="text-[12px] text-subtle">{rows.length}</span>}
      </div>
      <ScrollArea className="flex-1">
        <div className="mx-auto max-w-[900px] px-6 pb-10">
          {error && <p className="selectable mb-2 text-[12px] text-danger">{error}</p>}
          {rows === null && (
            <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
              <Loader2 size={14} className="animate-spin" />
              Yükleniyor…
            </div>
          )}
          {rows && rows.length === 0 && (
            <div className="flex flex-col items-center gap-2 py-16 text-center text-[13px] text-subtle">
              <FileText size={22} strokeWidth={1.5} />
              <span>Henüz başvuru paketi yok.</span>
              <span className="text-[12px]">Gelen Kutusu'nda bir ilan seçip "Başvuru hazırla"ya bas.</span>
            </div>
          )}
          <ul className="divide-y divide-border">
            {(rows ?? []).map((r) => (
              <li key={r.id}>
                <button type="button" onClick={() => onOpen(r.jobId)} className="flex w-full items-center gap-3 px-2 py-2.5 text-left cursor-default hover:bg-hover">
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[13px] font-medium">{r.title}</div>
                    <div className="truncate text-[12px] text-muted">
                      {r.company}
                      {r.deadlineAt && <span className="text-subtle"> · son başvuru {formatDate(r.deadlineAt)}</span>}
                    </div>
                  </div>
                  <Badge tone="outline">{r.lang === "tr" ? "TR" : "EN"}</Badge>
                  <Badge tone={statusTone[r.status] ?? "neutral"}>{statusLabel[r.status] ?? r.status}</Badge>
                  <span className="w-[84px] text-right text-[11.5px] text-subtle">{relativeTime(r.updatedAt)}</span>
                  <span
                    role="link"
                    className="text-[12px] text-accent hover:underline"
                    onClick={(e) => {
                      e.stopPropagation();
                      if (r.url) SystemService.OpenURL(r.url).catch(() => {});
                    }}
                  >
                    İlan
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </div>
      </ScrollArea>
    </div>
  );
}
