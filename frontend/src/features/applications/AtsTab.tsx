import { useEffect, useState } from "react";
import { CheckCircle2, Loader2, RefreshCw, XCircle } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { useT } from "../../i18n";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";

/** Renders the PDF and reads its text back, like an applicant tracking system would. */
export function AtsTab({ jobId, version }: { jobId: number; version: string }) {
  const t = useT();
  const [report, setReport] = useState<apply.ATSReport | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { begin } = useLatestRequest();

  const run = () => {
    const isLatest = begin();
    setBusy(true);
    setError("");
    ApplyService.CheckATS(jobId)
      .then((r) => isLatest() && setReport(r))
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setBusy(false));
  };

  // Re-check when the CV changed (version = the application's updatedAt).
  useEffect(run, [jobId, version]); // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <ScrollArea className="flex-1">
      <div className="max-w-[760px] space-y-3 px-6 py-4">
        <div className="flex items-center gap-2">
          <h2 className="text-[18px] font-bold">{t("applications.ats.title")}</h2>
          {report && (
            <span className={report.ok ? "text-[12px] text-success" : "text-[12px] text-warning"}>{report.ok ? t("applications.ats.allOk") : t("applications.ats.issues")}</span>
          )}
          <span className="flex-1" />
          <Button size="sm" variant="outline" disabled={busy} onClick={run}>
            {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
            {t("applications.ats.recheck")}
          </Button>
        </div>
        <p className="text-[12px] text-muted">
          {t("applications.ats.hint")}
        </p>
        {error && <p className="selectable text-[13px] text-risk">{error}</p>}
        {report && (
          <>
            <ul className="space-y-1">
              {(report.checks ?? []).map((c) => (
                <li key={c.name} className="selectable flex items-start gap-2 text-[13px]">
                  {c.ok ? <CheckCircle2 size={14} className="mt-0.5 shrink-0 text-success" /> : <XCircle size={14} className="mt-0.5 shrink-0 text-danger" />}
                  <span>
                    <span className="font-semibold">{c.name}</span>
                    {c.detail && <span className="text-muted"> — {c.detail}</span>}
                  </span>
                </li>
              ))}
            </ul>
            <details>
              <summary className="cursor-default text-[12px] text-muted hover:text-fg">{t("applications.ats.extracted", { method: report.method, count: report.pages })}</summary>
              <pre className="selectable mt-1.5 max-h-[420px] overflow-auto rounded-sm border border-border bg-paper p-3 text-[12px] leading-relaxed whitespace-pre-wrap">{report.text}</pre>
            </details>
          </>
        )}
      </div>
    </ScrollArea>
  );
}
