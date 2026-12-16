import { useEffect, useRef, useState } from "react";
import { CheckCircle2, Loader2, RefreshCw, XCircle } from "lucide-react";
import { ApplyService, apply } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { ScrollArea } from "../../components/ui/scroll-area";
import { errText } from "../../lib/errors";

/** Renders the PDF and reads its text back, like an applicant tracking system would. */
export function AtsTab({ jobId, version }: { jobId: number; version: string }) {
  const [report, setReport] = useState<apply.ATSReport | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const seq = useRef(0);

  const run = () => {
    const my = ++seq.current;
    setBusy(true);
    setError("");
    ApplyService.CheckATS(jobId)
      .then((r) => my === seq.current && setReport(r))
      .catch((e) => my === seq.current && setError(errText(e)))
      .finally(() => my === seq.current && setBusy(false));
  };

  // Re-check when the CV changed (version = the application's updatedAt).
  useEffect(run, [jobId, version]); // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <ScrollArea className="flex-1">
      <div className="mx-auto max-w-[760px] space-y-3 px-6 py-4">
        <div className="flex items-center gap-2">
          <h2 className="text-[13px] font-semibold">ATS kontrolü</h2>
          {report && (
            <span className={report.ok ? "text-[12px] text-success" : "text-[12px] text-warning"}>{report.ok ? "Her şey okunuyor" : "Dikkat edilecek noktalar var"}</span>
          )}
          <span className="flex-1" />
          <Button size="sm" variant="outline" disabled={busy} onClick={run}>
            {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
            Yeniden kontrol et
          </Button>
        </div>
        <p className="text-[12px] text-muted">
          CV PDF'e çevrilir, metni geri okunur: ad, e-posta, bölüm başlıkları, sıra, Türkçe karakterler ve anahtar beceriler bir başvuru sisteminin göreceği gibi kontrol edilir. Gerçek bir ATS'nin ayrıştırmasının aynısı olduğu doğrulanmış değildir.
        </p>
        {error && <p className="selectable text-[12px] text-danger">{error}</p>}
        {report && (
          <>
            <ul className="space-y-1">
              {(report.checks ?? []).map((c) => (
                <li key={c.name} className="selectable flex items-start gap-2 text-[12.5px]">
                  {c.ok ? <CheckCircle2 size={14} className="mt-0.5 shrink-0 text-success" /> : <XCircle size={14} className="mt-0.5 shrink-0 text-danger" />}
                  <span>
                    <span className="font-medium">{c.name}</span>
                    {c.detail && <span className="text-muted"> — {c.detail}</span>}
                  </span>
                </li>
              ))}
            </ul>
            <details>
              <summary className="cursor-default text-[12px] text-muted hover:text-fg">Çıkarılan metin ({report.method}, {report.pages} sayfa)</summary>
              <pre className="selectable mt-1.5 max-h-[420px] overflow-auto rounded-md border border-border bg-panel/60 p-3 text-[11.5px] leading-relaxed whitespace-pre-wrap">{report.text}</pre>
            </details>
          </>
        )}
      </div>
    </ScrollArea>
  );
}
