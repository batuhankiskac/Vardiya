import { useEffect, useRef, useState } from "react";
import { Bell, BellOff, ExternalLink, RefreshCw, Trash2, X } from "lucide-react";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { Select } from "../../components/ui/select";
import { cn } from "../../lib/cn";
import { confirmAction } from "../../lib/confirm";
import { errText } from "../../lib/errors";
import { formatDate } from "../../lib/format";
import { dragStyle, isMac, noDragStyle } from "../../lib/platform";
import { toast } from "../../lib/toast";
import { openExternal } from "../../lib/openExternal";
import { fmtDecimal, useT } from "../../i18n";
import { DateSelect } from "../tracker/DateFields";
import { ProgramsService, typeLabel, type ProgramView } from "./api";

import { EligibilityBadge, StatusBadge, windowText } from "./ListView";

/** Side panel: facts, window, tracking controls and the "Has it opened?" check. */
export function ProgramDetail({ it, onClose, onChanged }: { it: ProgramView; onClose: (deleted?: boolean) => void; onChanged: () => void }) {
  const t = useT();
  const leadOptions = [7, 14, 21, 30, 60].map((d) => ({ value: String(d), label: t("programs.detail.remind", { count: d }) }));
  const p = it.program;
  const [lead, setLead] = useState(String(it.tracking.leadDays || 14));
  const [open, setOpen] = useState(it.window.confidence === "verified" ? it.window.open : "");
  const [close, setClose] = useState(it.window.confidence === "verified" ? it.window.close : "");
  const [busy, setBusy] = useState(false);
  const shownYear = it.window.year || new Date().getFullYear();
  const year = Number((open || close).slice(0, 4)) || shownYear;

  // An estimate may come from a date the user stored for another year, by mistake too.
  const stored = (p.windows ?? []).filter((w) => w.source === "user").map((w) => w.year);
  const clearYear = it.window.confidence === "verified" ? shownYear : stored.length ? Math.max(...stored) : 0;

  useEffect(() => setLead(String(it.tracking.leadDays || 14)), [it.program.id, it.tracking.leadDays]);
  useEffect(() => {
    setOpen(it.window.confidence === "verified" ? it.window.open : "");
    setClose(it.window.confidence === "verified" ? it.window.close : "");
  }, [it.program.id, it.window.open, it.window.close, it.window.confidence]);

  // Dates moved to another year replace the shown window instead of adding one.
  const saveWindow = async () => {
    if (!open && !close) return ProgramsService.SetWindow(p.id, clearYear, "", "");
    await ProgramsService.SetWindow(p.id, year, open, close);
    if (it.window.confidence === "verified" && year !== shownYear) await ProgramsService.SetWindow(p.id, shownYear, "", "");
  };

  // "Track" and "Untrack" replace each other, and a disabled button loses the focus.
  const tracking = useRef<HTMLElement>(null);
  const pressed = useRef<Element | null>(null);
  useEffect(() => {
    const was = pressed.current;
    if (busy || !was || (document.activeElement && document.activeElement !== document.body)) return;
    if (was.isConnected) (was as HTMLElement).focus();
    else {
      pressed.current = null;
      tracking.current?.querySelector<HTMLElement>("button:not(:disabled)")?.focus();
    }
  }, [busy, it.tracking.tracked]);

  const run = (fn: () => Promise<unknown>, ok?: string) => {
    pressed.current = document.activeElement?.closest("aside button") ?? null;
    setBusy(true);
    fn()
      .then(() => ok && toast(ok, "success"))
      .catch((e) => toast(errText(e), "error"))
      .finally(() => {
        setBusy(false);
        onChanged();
      });
  };

  const remove = async () => {
    if (await confirmAction(t("programs.detail.confirmDelete", { name: `${p.company}: ${p.name}` }), t("common.delete"))) run(() => ProgramsService.Delete(p.id).then(() => onClose(true)));
  };

  return (
    <aside className="flex w-[360px] shrink-0 flex-col border-l border-grid bg-sheet">
      <div className={cn("flex shrink-0 items-start gap-2 px-4 pb-2", isMac ? "min-h-12 pt-3" : "min-h-10 pt-2")} style={dragStyle}>
        <div className="min-w-0 flex-1" style={noDragStyle}>
          <div className="truncate text-[13px] font-semibold">{p.company}</div>
          <div className="text-[18px] leading-snug font-bold">{p.name}</div>
        </div>
        <Button size="icon" variant="ghost" style={noDragStyle} onClick={() => onClose()} title={t("common.close")} aria-label={t("common.close")}>
          <X size={14} />
        </Button>
      </div>
      <ScrollArea className="flex-1">
        <div className="space-y-4 px-4 pt-2 pb-6 text-[13px]">
          <div className="flex flex-wrap gap-1.5">
            <Badge tone="outline">{typeLabel(p.type)}</Badge>
            <StatusBadge it={it} />
            <EligibilityBadge it={it} />
            {p.source === "youthall" && <Badge tone="outline">Youthall</Badge>}
            {p.source === "user" && <Badge tone="outline">{t("programs.detail.addedByYou")}</Badge>}
          </div>

          <section className="border-t border-grid pt-3">
            <h3 className="mb-1 text-[15px] font-bold">{t("programs.detail.window")}</h3>
            <div>{windowText(it)}</div>
            {it.window.confidence !== "verified" && it.window.source && (
              <p className="mt-0.5 text-[12px] text-muted">{t("programs.detail.windowSource", { source: it.window.source })}</p>
            )}
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <DateSelect key={`open-${p.id}`} value={open} onChange={setOpen} label={t("programs.detail.opens")} />
              <span className="text-muted">–</span>
              <DateSelect key={`close-${p.id}`} value={close} onChange={setClose} label={t("programs.detail.deadline")} />
            </div>
            <div className="mt-1.5 flex gap-2">
              <Button size="sm" variant="outline" disabled={busy || (!open && !close && !clearYear)} onClick={() => run(saveWindow, t("programs.detail.dateSaved"))}>
                {open || close ? t("programs.detail.saveDate", { year }) : t("programs.detail.clearDate", { year: clearYear || year })}
              </Button>
            </div>
          </section>

          <section className="space-y-1 border-t border-grid pt-3">
            <h3 className="mb-1 text-[15px] font-bold">{t("programs.detail.conditions")}</h3>
            <dl className="grid grid-cols-[96px_1fr] gap-x-3 gap-y-0.5">
              {p.location && (
                <>
                  <dt className="text-muted">{t("programs.detail.location")}</dt>
                  <dd>{p.location}</dd>
                </>
              )}
              {p.classes && p.classes.length > 0 && (
                <>
                  <dt className="text-muted">{t("programs.detail.classes")}</dt>
                  <dd>
                    {p.classes.join(", ")}
                    {p.newGradOk ? t("programs.detail.andNewGrad") : ""}
                  </dd>
                </>
              )}
              {p.departments && p.departments.length > 0 && (
                <>
                  <dt className="text-muted">{t("programs.detail.departments")}</dt>
                  <dd>{p.departments.join(", ")}</dd>
                </>
              )}
              {p.minGpa > 0 && (
                <>
                  <dt className="text-muted">{t("programs.detail.minGpa")}</dt>
                  <dd>{fmtDecimal(p.minGpa, 2)}</dd>
                </>
              )}
            </dl>
            {(!p.classes || p.classes.length === 0) && p.newGradOk && <div>{t("programs.detail.newGradOpen")}</div>}
            <ul className="list-disc pl-4 text-[12px] text-muted">
              {(it.eligibility.reasons ?? []).map((r) => (
                <li key={r}>{r}</li>
              ))}
            </ul>
            {p.notes && <p className="text-[12px] text-muted">{p.notes}</p>}
          </section>

          <section ref={tracking} className="space-y-2 border-t border-grid pt-3">
            <h3 className="mb-1 text-[15px] font-bold">{t("programs.detail.tracking")}</h3>
            {it.tracking.tracked ? (
              <>
                <Select aria-label={t("common.remindMe")} value={lead} onValueChange={setLead} options={leadOptions} />
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => run(() => ProgramsService.Track(p.id, Number(lead)), t("programs.detail.reminderUpdated"))}>
                    {t("programs.detail.update")}
                  </Button>
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => run(() => ProgramsService.Untrack(p.id))}>
                    <BellOff size={13} /> {t("programs.detail.untrack")}
                  </Button>
                  <Button size="sm" variant="outline" disabled={busy || !p.url} onClick={() => run(() => ProgramsService.CheckNow(p.id), t("programs.detail.pageChecked"))}>
                    <RefreshCw size={13} className={busy ? "animate-spin" : ""} /> {t("programs.detail.checkNow")}
                  </Button>
                </div>
                {it.tracking.checkedAt && <p className="text-[12px] text-muted">{t("programs.detail.lastCheck", { date: formatDate(it.tracking.checkedAt) })}</p>}
                {it.openNow && it.tracking.applyUrl && (
                  <Button size="sm" variant="primary" onClick={() => openExternal(it.tracking.applyUrl)}>
                    <ExternalLink size={12} /> {t("programs.detail.apply")}
                  </Button>
                )}
              </>
            ) : (
              <>
                <Select aria-label={t("common.remindMe")} value={lead} onValueChange={setLead} options={leadOptions} />
                <Button size="sm" variant="primary" disabled={busy} onClick={() => run(() => ProgramsService.Track(p.id, Number(lead)), t("programs.detail.nowTracking"))}>
                  <Bell size={13} /> {t("programs.detail.track")}
                </Button>
                <p className="text-[12px] text-muted">{t("programs.detail.trackHint")}</p>
              </>
            )}
          </section>

          <div className="flex flex-wrap gap-2">
            {p.url && (
              <Button size="sm" variant="outline" onClick={() => openExternal(p.url)}>
                <ExternalLink size={12} /> {t("programs.detail.programPage")}
              </Button>
            )}
            {p.source !== "seed" && (
              <Button
                size="sm"
                variant="danger"
                disabled={busy}
                onClick={remove}
              >
                <Trash2 size={13} /> {t("common.delete")}
              </Button>
            )}
          </div>
        </div>
      </ScrollArea>
    </aside>
  );
}
