import { useCallback, useEffect, useState } from "react";
import { FileText, Loader2 } from "lucide-react";
import { ApplyService, model } from "../../lib/api";
import { Badge, type BadgeTone } from "../../components/ui/badge";
import { ScrollArea } from "../../components/ui/scroll-area";
import { useT } from "../../i18n";
import { dragStyle, headerClass } from "../../lib/platform";
import { errText } from "../../lib/errors";
import { openExternal } from "../../lib/openExternal";
import { formatDeadlineDate, relativeTime } from "../../lib/format";
import { cn } from "../../lib/cn";
import { EmptyState } from "../../components/EmptyState";
import { PackageScreen } from "./PackageScreen";
import { variantLabel } from "./shared";
import { shownStatus } from "./status";

const statusTone: Record<string, BadgeTone> = { draft: "neutral", ready: "accent", applied: "success" };
const statusKey = { draft: "applications.list.statusDraft", ready: "applications.list.statusReady", applied: "applications.list.statusApplied" } as const;

interface Props {
  /** Job whose package is open (null = the list). */
  jobId: number | null;
  active: boolean;
  onOpen: (jobId: number | null) => void;
  onOpenProfile: () => void;
  onOpenSettings: () => void;
  /** Go to the inbox (empty state next step). Optional: without it the empty state has no button. */
  onOpenInbox?: () => void;
  /** A package or job state changed: the inbox should refetch. */
  onChanged: () => void;
}

export function ApplicationsPage({ jobId, active, onOpen, onOpenProfile, onOpenSettings, onOpenInbox, onChanged }: Props) {
  const t = useT();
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
        active={active}
        onBack={() => onOpen(null)}
        onMoved={onOpen}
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
      <div className={cn("flex shrink-0 items-baseline gap-3 border-b border-grid px-6", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">{t("applications.list.title")}</h1>
        {rows && <span className="text-[13px] text-muted">{t("applications.list.packages", { count: rows.length })}</span>}
      </div>
      <ScrollArea className="flex-1">
        <div className="max-w-[1040px] px-6 pb-12">
          {error && <p className="selectable mt-3 text-[13px] text-risk">{t("applications.list.loadError", { error })}</p>}
          {rows === null && !error && (
            <div className="flex items-center gap-2 py-8 text-[13px] text-subtle">
              <Loader2 size={14} className="animate-spin" />
              {t("common.loading")}
            </div>
          )}
          {rows && rows.length === 0 && (
            <div className="flex min-h-[320px]">
              <EmptyState
                icon={<FileText size={20} strokeWidth={1.5} />}
                title={t("applications.list.emptyTitle")}
                hint={t("applications.list.emptyHint")}
                action={onOpenInbox ? { label: t("applications.list.goInbox"), onClick: onOpenInbox } : undefined}
              />
            </div>
          )}
          <ul>
            {(rows ?? []).map((r) => ({ ...r, status: shownStatus(r.status, r.userState) })).map((r) => (
              <li key={r.id} className="flex items-center gap-3 border-b border-grid pr-2 hover:bg-hover">
                <button type="button" onClick={() => onOpen(r.jobId)} className="flex min-w-0 flex-1 items-center gap-3 py-2.5 pl-2 text-left cursor-default">
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[13px] font-semibold">{r.title}</div>
                    <div className="flex gap-3 truncate text-[12px] text-muted">
                      <span className="text-ink">{r.company}</span>
                      <span className="text-subtle" title={t("applications.list.variantTitle")}>
                        {variantLabel(r.profileVariant)}
                      </span>
                      {r.deadlineAt && <span>{t("applications.list.deadline", { date: formatDeadlineDate(r.deadlineAt) })}</span>}
                    </div>
                  </div>
                  <Badge tone="outline">{r.lang === "tr" ? "TR" : "EN"}</Badge>
                  <Badge tone={statusTone[r.status] ?? "neutral"}>{r.status in statusKey ? t(statusKey[r.status as keyof typeof statusKey]) : r.status}</Badge>
                  <span className="w-[84px] text-right text-[12px] text-muted">{relativeTime(r.updatedAt)}</span>
                </button>
                <button type="button" className="shrink-0 cursor-default rounded-sm text-[12px] font-semibold text-lacivert hover:underline" onClick={() => openExternal(r.url)}>
                  {t("applications.list.posting")}
                </button>
              </li>
            ))}
          </ul>
        </div>
      </ScrollArea>
    </div>
  );
}
