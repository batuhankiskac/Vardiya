import { useCallback, useEffect, useState } from "react";
import { Loader2, Mail, RefreshCw } from "lucide-react";
import { Badge, type BadgeTone } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";
import { formatDate, formatDateTime } from "../../lib/format";
import { tDynamic, useT } from "../../i18n";
import { EmailService, type EmailResponse, type EmailResponseSummary } from "./api";

const kindLabel = (kind: string) => tDynamic(`tracker.email.kind.${kind}`, undefined, kind);

const kindTones: Record<string, BadgeTone> = {
  interview: "accent",
  offer: "success",
  rejected: "danger",
  received: "neutral",
};

/** Compact tracker strip: scans the mailbox for employer responses and lists recent detections. */
export function EmailResponsesPanel({ active, onUpdated }: { active: boolean; onUpdated: () => void }) {
  const t = useT();
  const [responses, setResponses] = useState<EmailResponse[] | null>(null);
  const [configured, setConfigured] = useState<boolean | null>(null);
  const [auto, setAuto] = useState({ last: "", error: "" }); // the hourly check in the background
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");

  const load = useCallback(() => {
    EmailService.ResponseLog(8)
      .then((rows) => {
        setResponses(rows ?? []);
        setError("");
      })
      .catch((e) => setError(errText(e)));
    EmailService.GetIMAP()
      .then((s) => {
        setConfigured(s.configured && s.hasPassword);
        setAuto({ last: s.lastReplyCheck, error: s.replyCheckError });
      })
      .catch(() => setConfigured(false));
  }, []);

  useEffect(() => {
    if (active) load();
  }, [active, load]);

  const scan = () => {
    setBusy(true);
    setError("");
    setStatus("");
    EmailService.CheckResponses()
      .then((sum: EmailResponseSummary) => {
        setStatus(
          sum.updated > 0
            ? t("tracker.email.scannedUpdated", { scanned: sum.scanned, detected: sum.detected, updated: sum.updated })
            : t("tracker.email.scanned", { scanned: sum.scanned, detected: sum.detected }),
        );
        if (sum.updated > 0) onUpdated();
        return Promise.all([EmailService.ResponseLog(8), EmailService.GetIMAP()])
          .then(([rows, s]) => {
            setResponses(rows ?? []);
            setConfigured(s.configured && s.hasPassword);
            setAuto({ last: s.lastReplyCheck, error: s.replyCheckError });
          })
          .catch(() => {});
      })
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  // IMAP not set up: one quiet line instead of a block (there is nothing to scan yet).
  if (configured === false && !error) {
    return (
      <section className="flex items-center gap-2 border-b border-grid bg-paper px-6 py-1 text-[12px] text-muted">
        <Mail size={12} className="shrink-0" />
        <span className="truncate">{t("tracker.email.off")}</span>
      </section>
    );
  }

  return (
    <section className="border-b border-grid bg-paper px-6 py-2">
      <div className="flex items-center gap-2.5">
        <Mail size={13} className="shrink-0 text-muted" />
        <span className="shrink-0 text-[13px] font-bold">{t("tracker.email.title")}</span>
        {responses && responses.length > 0 && <span className="shrink-0 text-[12px] text-muted">{t("tracker.email.last", { n: responses.length })}</span>}
        {status && <span className="truncate text-[12px] text-muted">{status}</span>}
        {error && <span className="selectable truncate text-[12px] text-risk">{error}</span>}
        <Button size="sm" variant="outline" className="ml-auto" disabled={busy} onClick={scan}>
          {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
          {t("tracker.email.scan")}
        </Button>
      </div>
      {auto.error && !error && (
        <p className="selectable mt-1.5 text-[12px] text-warning">
          {t("tracker.email.autoFailed", { error: auto.error })} {t("tracker.email.autoLast", { when: auto.last ? formatDateTime(auto.last) : t("tracker.email.never") })}
        </p>
      )}
      {configured !== false && !auto.error && responses && responses.length === 0 && (
        <p className="mt-1.5 text-[12px] text-muted">
          {t("tracker.email.none")}
        </p>
      )}
      {responses && responses.length > 0 && (
        <ul className="scroll-thin mt-1.5 max-h-[132px] overflow-auto border-y border-grid">
          {responses.map((r) => (
            <li
              key={r.messageId}
              className="grid grid-cols-[72px_minmax(0,1fr)_auto] items-center gap-x-2.5 border-b border-grid/70 px-1 py-1.5 text-[12px] last:border-b-0"
            >
              <Badge tone={kindTones[r.kind] ?? "outline"}>{kindLabel(r.kind)}</Badge>
              <span className="flex min-w-0 items-baseline gap-2.5">
                <span className="shrink-0 truncate font-semibold">
                  {r.jobId > 0 ? [r.company, r.jobTitle].filter(Boolean).join(" · ") : t("tracker.email.unmatched")}
                </span>
                {r.subject && <span className="truncate text-muted">{r.subject}</span>}
              </span>
              <span className="text-[11px] whitespace-nowrap text-muted">{formatDate(r.receivedAt)}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
