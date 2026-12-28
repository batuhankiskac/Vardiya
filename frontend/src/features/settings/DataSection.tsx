import { useCallback, useEffect, useState } from "react";
import { Download, FolderOpen, RotateCcw, Trash2, Upload, Wand2 } from "lucide-react";
import { DataService, type DataInfo, type ImportPreview } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { emitCommand } from "../../lib/commands";
import { errText } from "../../lib/errors";
import { formatDateTime } from "../../lib/format";
import { toast } from "../../lib/toast";
import { fmtDate, fmtDecimal, fmtNumber, tRich, useT } from "../../i18n";
import { ExportJobsCSV, GetAutoBackupInfo, SetAutoBackupHours } from "../../../bindings/github.com/batuhankiskac/vardiya/services/dataservice";
import type { AutoBackupInfo } from "../../../bindings/github.com/batuhankiskac/vardiya/services/models";

function mb(n: number): string {
  return `${fmtDecimal(n / (1024 * 1024))} MB`;
}

function Row({ title, hint, children }: { title: string; hint: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-4 border-b border-grid py-2.5 last:border-0">
      <div className="min-w-0 flex-1">
        <div className="text-[13px] font-semibold">{title}</div>
        <div className="truncate text-[12px] text-subtle" title={hint}>
          {hint}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-2">{children}</div>
    </div>
  );
}

type Pending = { kind: "import" | "reset"; preBackup: string } | null;

/**
 * Settings → Veri: backup export/import, data folder, database reset. Import
 * and reset are staged and take effect when the app is reopened; both take an
 * automatic backup first. API keys are never part of a backup.
 */
export function DataSection({ active }: { active: boolean }) {
  const t = useT();
  const [info, setInfo] = useState<DataInfo | null>(null);
  const [auto, setAuto] = useState<AutoBackupInfo | null>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [resetStep, setResetStep] = useState<0 | 1 | 2>(0);
  const [resetText, setResetText] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [pending, setPending] = useState<Pending>(null);

  const load = useCallback(() => {
    DataService.Info()
      .then(setInfo)
      .catch(() => {});
    GetAutoBackupInfo()
      .then(setAuto)
      .catch(() => {});
  }, []);
  // Automatic backups are made while another screen is open.
  useEffect(() => {
    if (active) load();
  }, [active, load]);

  const run = async (name: string, fn: () => Promise<void>) => {
    setBusy(name);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy("");
      load();
    }
  };

  const exportAll = () =>
    run("export", async () => {
      const r = await DataService.ExportBackup();
      if (!r.path) return;
      const parts = [mb(r.bytes), t("settings.data.jobsN", { count: r.jobs })];
      if (r.hasProfile) parts.push(t("settings.data.profilePart"));
      if (r.applications) parts.push(t("settings.data.applicationFiles", { count: r.applications }));
      toast(t("settings.data.backupSaved", { parts: parts.join(", ") }), "success");
    });

  const exportCsv = () =>
    run("csv", async () => {
      const r = await ExportJobsCSV();
      if (!r.path) return;
      toast(t("settings.data.csvSaved", { count: r.jobs, bytes: fmtNumber(r.bytes) }), "success");
    });

  const changeAutoHours = (v: string) =>
    run("auto", async () => {
      await SetAutoBackupHours(Number(v));
      toast(Number(v) === 0 ? t("settings.data.autoOff") : v === "24" ? t("settings.data.autoDaily") : t("settings.data.autoWeekly"), "success");
    });

  const pick = () =>
    run("pick", async () => {
      const p = await DataService.PickImport();
      if (p.path) setPreview(p);
    });

  const confirmImport = () =>
    run("import", async () => {
      if (!preview) return;
      const r = await DataService.ApplyImport(preview.path);
      setPreview(null);
      setPending({ kind: "import", preBackup: r.preBackup });
    });

  // The typed confirmation word follows the UI language ("SIFIRLA" / "RESET").
  const resetWord = t("settings.data.resetWord");
  const closeReset = () => {
    setResetStep(0);
    setResetText("");
  };

  const doReset = () =>
    run("reset", async () => {
      const r = await DataService.ResetDB();
      closeReset();
      setPending({ kind: "reset", preBackup: r.preBackup });
    });

  return (
    <section className="mt-6">
      <h2 className="text-[18px] font-bold">{t("settings.data.title")}</h2>
      <p className="mt-0.5 mb-2 text-[12px] text-muted">
        {t("settings.data.hint")}
      </p>
      {error && <div className="mb-2 text-[13px] text-risk">{error}</div>}

      {(pending || info?.pending) && (
        <div className="mb-3 border-l-2 border-warning bg-warning/8 px-4 py-3 text-[13px] leading-relaxed">
          <div className="font-semibold">{!pending ? t("settings.data.changeReady") : pending.kind === "import" ? t("settings.data.importReady") : t("settings.data.resetReady")}</div>
          <div className="mt-0.5 text-muted">
            {pending ? tRich("settings.data.pendingHint", { path: <span className="selectable break-all">{pending.preBackup}</span> }) : t("settings.data.pendingShort")}
          </div>
          <div className="mt-2 flex gap-2">
            <Button size="sm" variant="primary" onClick={() => DataService.Quit()}>
              {t("settings.data.quitNow")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() =>
                DataService.CancelPending()
                  .then(() => {
                    setPending(null);
                    load();
                  })
                  .catch((e) => setError(errText(e)))
              }
            >
              {t("common.cancel")}
            </Button>
          </div>
        </div>
      )}

      <div className="border-y border-grid">
        <Row title={t("settings.data.export")} hint={t("settings.data.exportHint")}>
          <Button variant="outline" disabled={busy !== ""} onClick={exportAll}>
            <Download size={13} /> {t("settings.data.exportButton")}
          </Button>
        </Row>
        <Row title={t("settings.data.import")} hint={t("settings.data.importHint")}>
          <Button variant="outline" disabled={busy !== ""} onClick={pick}>
            <Upload size={13} /> {t("settings.data.importButton")}
          </Button>
        </Row>
        <Row title={t("settings.data.csv")} hint={t("settings.data.csvHint")}>
          <Button variant="outline" disabled={busy !== ""} onClick={exportCsv}>
            <Download size={13} /> {t("settings.data.csvButton")}
          </Button>
        </Row>
        <Row
          title={t("settings.data.auto")}
          hint={
            auto
              ? `${t("settings.data.autoLast", { when: auto.last ? formatDateTime(auto.last) : t("settings.data.notYet") })} ${t("settings.data.autoHint")}`
              : t("settings.data.autoHint")
          }
        >
          <Select
            aria-label={t("settings.data.auto")}
            className="w-[120px]"
            value={String(auto?.hours ?? 0)}
            disabled={busy !== ""}
            onValueChange={changeAutoHours}
            options={[
              { value: "0", label: t("settings.data.off") },
              { value: "24", label: t("settings.data.daily") },
              { value: "168", label: t("settings.data.weekly") },
            ]}
          />
        </Row>
        {!!auto?.hours && auto.error && <p className="selectable border-b border-grid py-2 text-[13px] text-risk">{t("settings.data.autoFailed", { error: auto.error })}</p>}
        <Row title={t("settings.data.folder")} hint={info?.dir ?? ""}>
          <Button variant="outline" onClick={() => DataService.OpenDataFolder().catch((e) => setError(errText(e)))}>
            <FolderOpen size={13} /> {t("common.open")}
          </Button>
        </Row>
        <Row title={t("settings.data.backups")} hint={info && (info.backups ?? []).length > 0 ? t("settings.data.backupsCount", { count: (info.backups ?? []).length }) : t("settings.data.none")}>
          <Button variant="outline" onClick={() => DataService.OpenBackupsFolder().catch((e) => setError(errText(e)))}>
            <FolderOpen size={13} /> {t("common.open")}
          </Button>
        </Row>
        <Row title={t("settings.data.wizard")} hint={t("settings.data.wizardHint")}>
          <Button variant="outline" onClick={() => emitCommand("open-onboarding")}>
            <Wand2 size={13} /> {t("settings.data.reopen")}
          </Button>
        </Row>
        <Row title={t("settings.data.reset")} hint={t("settings.data.resetHint")}>
          <Button variant="danger" disabled={busy !== ""} onClick={() => setResetStep(1)}>
            <Trash2 size={13} /> {t("settings.data.resetButton")}
          </Button>
        </Row>
      </div>

      <Dialog open={preview !== null} title={t("settings.data.restoreTitle")} onClose={() => setPreview(null)} className="w-[460px]">
        {preview && (
          <div className="text-[13px]">
            <p>{t("settings.data.restoreLead")}</p>
            <ul className="mt-2 space-y-0.5 text-[13px] text-muted">
              <li>{t("settings.data.takenAt", { when: preview.createdAt ? fmtDate(preview.createdAt, { dateStyle: "medium", timeStyle: "short" }) : t("settings.data.unknown") })}</li>
              <li>{t("settings.data.jobsLine", { n: fmtNumber(preview.jobs) })}</li>
              <li>{t("settings.data.profileLine", { value: preview.hasProfile ? t("settings.data.profileYes") : t("settings.data.profileNo") })}</li>
              <li>{t("settings.data.appFilesLine", { n: preview.applications })}</li>
              <li>{t("settings.data.sizeLine", { size: mb(preview.bytes) })}</li>
            </ul>
            <p className="mt-3 text-[12px] text-muted">{t("settings.data.restoreNote")}</p>
            {error && <p className="mt-2 text-risk">{error}</p>}
            <div className="mt-3 flex justify-end gap-2">
              <Button variant="ghost" onClick={() => setPreview(null)}>
                {t("common.cancel")}
              </Button>
              <Button variant="primary" disabled={busy !== ""} onClick={confirmImport}>
                <RotateCcw size={13} /> {t("settings.data.restore")}
              </Button>
            </div>
          </div>
        )}
      </Dialog>

      <Dialog open={resetStep > 0} title={t("settings.data.reset")} onClose={closeReset} className="w-[460px]">
        {resetStep === 1 && (
          <div className="text-[13px]">
            <p>{t("settings.data.resetWarn")}</p>
            <div className="mt-3 flex justify-end gap-2">
              <Button variant="ghost" onClick={closeReset}>
                {t("common.cancel")}
              </Button>
              <Button variant="danger" onClick={() => {
                  setError("");
                  setResetStep(2);
                }}>
                {t("common.continue")}
              </Button>
            </div>
          </div>
        )}
        {resetStep === 2 && (
          <div className="text-[13px]">
            <p>{tRich("settings.data.typeToConfirm", { word: <span className="font-semibold">{resetWord}</span> })}</p>
            <Input aria-label={resetWord} className="mt-2" autoFocus
              value={resetText}
              onChange={(e) => setResetText(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && resetText === resetWord && doReset()}
            />
            {error && <p className="mt-2 text-risk">{error}</p>}
            <div className="mt-3 flex justify-end gap-2">
              <Button variant="ghost" onClick={closeReset}>
                {t("common.cancel")}
              </Button>
              <Button variant="danger" disabled={resetText !== resetWord || busy !== ""} onClick={doReset}>
                {t("settings.data.reset")}
              </Button>
            </div>
          </div>
        )}
      </Dialog>
    </section>
  );
}
