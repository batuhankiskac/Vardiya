import { useState } from "react";
import { Link2, Mail, Plus } from "lucide-react";
import { PipelineService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Menu } from "../../components/ui/menu";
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
  const { confirm, setConfirm, busy, msg, report, askCount, track } = useConfirmedRun<number[]>(filter);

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
      () => PipelineService.Extractable(filter, false).then((ids) => ids ?? []),
      (n) => {
        if (n.length === 0) report(t("inbox.extract.allDone"));
        else setConfirm(n);
      },
    );

  // Palette commands share the button flows (including the cost confirmation).
  useCommand("extract-filtered", askFiltered);
  useCommand("add-url", () => setAddOpen(true));
  useCommand("email-import", () => setEmailOpen(true));

  const doFiltered = () => {
    const asked = confirm ?? [];
    setConfirm(null);
    track(() =>
      PipelineService.ExtractFiltered(filter, false, asked).then((n) => {
        report(t("inbox.extract.queuedN", { count: n }));
        onQueued();
      }),
    );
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
      {/* URL and e-mail import share one button to keep the toolbar to one row. */}
      <span className="order-1 ml-auto">
        <Menu
          size="sm"
          className="right-0 w-[220px]"
          title={t("inbox.extract.addTitle")}
          trigger={
            <>
              <Plus size={12} />
              {t("common.add")}
            </>
          }
          items={[
            { label: t("inbox.extract.addUrl"), icon: <Link2 size={13} />, onClick: () => setAddOpen(true) },
            { label: t("inbox.extract.addEmail"), icon: <Mail size={13} />, title: t("inbox.extract.addEmailTitle"), onClick: () => setEmailOpen(true) },
          ]}
        />
      </span>
      {confirm !== null && (
        <div className="order-2 mt-1 flex basis-full flex-wrap items-center gap-2 rounded-sm border-l-2 border-lacivert bg-accent-soft px-2 py-1.5 text-[13px]">
          <span>{t("inbox.extract.confirm", { count: confirm.length })}</span>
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
