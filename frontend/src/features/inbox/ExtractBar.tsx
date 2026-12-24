import { useEffect, useRef, useState } from "react";
import { Link2, Mail, Plus } from "lucide-react";
import { PipelineService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { useCommand } from "../../lib/commands";
import { useConfirmedRun } from "./useConfirmedRun";
import { AddUrlDialog } from "./AddUrlDialog";
import { EmailImportDialog } from "./EmailImportDialog";
import { useT } from "../../i18n";

interface Props {
  filter: model.JobFilter;
  selectedId: number | null;
  /** Called after jobs were queued or added, so the list refetches. */
  onQueued: () => void;
  onAdded: (jobId: number, title: string) => void;
}

/**
 * Extraction controls of the inbox: selected job, whole filtered list (with a
 * confirmation that shows how many jobs will be sent to the provider), and
 * the "Add" menu (URL, email). The auto-extract toggle lives in Ayarlar.
 */
export function ExtractBar({ filter, selectedId, onQueued, onAdded }: Props) {
  const t = useT();
  const [addOpen, setAddOpen] = useState(false);
  const [emailOpen, setEmailOpen] = useState(false);
  // The shared count → confirm → run flow: filter guard, busy flag, message line.
  const { confirm, setConfirm, busy, msg, report, askCount, track } = useConfirmedRun<number>(filter);

  const extractSelected = () => {
    if (selectedId == null) return;
    track(() =>
      PipelineService.ExtractJobs([selectedId], false).then((n) => {
        report(n > 0 ? t("inbox.extract.queued") : t("inbox.extract.alreadyQueued"));
        onQueued();
      }),
    );
  };

  const askFiltered = () =>
    askCount(
      () => PipelineService.CountExtractable(filter, false),
      (n) => {
        if (n === 0) report(t("inbox.extract.allDone"));
        else setConfirm(n);
      },
    );

  // Palette commands share the button flows (including the cost confirmation).
  useCommand("extract-filtered", askFiltered);
  useCommand("add-url", () => setAddOpen(true));
  useCommand("email-import", () => setEmailOpen(true));

  const doFiltered = () => {
    setConfirm(null);
    track(() =>
      PipelineService.ExtractFiltered(filter, false).then((n) => {
        report(t("inbox.extract.queuedN", { count: n }));
        onQueued();
      }),
    );
  };

  // "Add" menu: URL and e-mail import share one button to keep the toolbar to one row.
  const [menu, setMenu] = useState(false);
  const menuRef = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!menu) return;
    const close = (e: MouseEvent) => {
      if (!menuRef.current?.contains(e.target as Node)) setMenu(false);
    };
    const esc = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (menuRef.current?.contains(document.activeElement)) menuRef.current.querySelector("button")?.focus();
      setMenu(false);
    };
    window.addEventListener("mousedown", close);
    window.addEventListener("keydown", esc);
    return () => {
      window.removeEventListener("mousedown", close);
      window.removeEventListener("keydown", esc);
    };
  }, [menu]);
  const pick = (fn: () => void) => {
    menuRef.current?.querySelector("button")?.focus(); // the item goes away; the dialog gives the focus back here
    setMenu(false);
    fn();
  };

  // Rendered as `contents` inside the inbox action row: buttons are row items,
  // confirmations and messages take a full line below them (order-2).
  return (
    <div className="contents">
      <Button size="sm" variant="outline" disabled={busy || selectedId == null} onClick={extractSelected} title={t("inbox.extract.extractTitle")}>
        {t("inbox.extract.extract")}
      </Button>
      <Button size="sm" variant="outline" disabled={busy} onClick={askFiltered} title={t("inbox.extract.extractListTitle")}>
        {t("inbox.extract.extractList")}
      </Button>
      <span ref={menuRef} className="relative order-1 ml-auto">
        <Button size="sm" variant="ghost" active={menu} aria-haspopup="menu" aria-expanded={menu} onClick={() => setMenu((m) => !m)} title={t("inbox.extract.addTitle")}>
          <Plus size={12} />
          {t("common.add")}
        </Button>
        {menu && (
          <div role="menu" className="anim-pop absolute top-7 right-0 z-30 w-[220px] rounded-lg border border-grid bg-sheet py-1 shadow-pop">
            <button type="button" role="menuitem" className="flex h-8 w-full cursor-default items-center gap-2 px-3 text-left text-[13px] hover:bg-hover" onClick={() => pick(() => setAddOpen(true))}>
              <Link2 size={13} className="text-muted" />
              {t("inbox.extract.addUrl")}
            </button>
            <button type="button" role="menuitem" className="flex h-8 w-full cursor-default items-center gap-2 px-3 text-left text-[13px] hover:bg-hover" onClick={() => pick(() => setEmailOpen(true))} title={t("inbox.extract.addEmailTitle")}>
              <Mail size={13} className="text-muted" />
              {t("inbox.extract.addEmail")}
            </button>
          </div>
        )}
      </span>
      {confirm !== null && (
        <div className="order-2 mt-1 flex basis-full flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1.5 text-[13px]">
          <span>{t("inbox.extract.confirm", { count: confirm })}</span>
          <Button size="sm" variant="primary" onClick={doFiltered}>
            {t("inbox.extract.confirmYes")}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setConfirm(null)}>
            {t("common.cancel")}
          </Button>
        </div>
      )}
      {msg && <div className="order-2 basis-full px-1.5 text-[12px] text-muted selectable">{msg}</div>}
      <AddUrlDialog open={addOpen} onClose={() => setAddOpen(false)} onAdded={onAdded} onLate={onQueued} />
      <EmailImportDialog open={emailOpen} onClose={() => setEmailOpen(false)} onAdded={onQueued} />
    </div>
  );
}
