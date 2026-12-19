import { useCallback, useEffect, useState } from "react";
import { Loader2, Mail, RefreshCw } from "lucide-react";
import { Badge, type BadgeTone } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { errText } from "../../lib/errors";
import { formatDate } from "../../lib/format";
import { EmailService, type EmailResponse, type EmailResponseSummary } from "./api";

const kindLabels: Record<string, string> = {
  interview: "Mülakat",
  offer: "Teklif",
  rejected: "Reddedildi",
  received: "Alındı",
};

const kindTones: Record<string, BadgeTone> = {
  interview: "accent",
  offer: "success",
  rejected: "danger",
  received: "neutral",
};

/** Compact tracker strip: scans the mailbox for employer responses and lists recent detections. */
export function EmailResponsesPanel({ active, onUpdated }: { active: boolean; onUpdated: () => void }) {
  const [responses, setResponses] = useState<EmailResponse[] | null>(null);
  const [configured, setConfigured] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");

  const load = useCallback(() => {
    EmailService.ResponseLog(8)
      .then((rows) => setResponses(rows ?? []))
      .catch((e) => setError(errText(e)));
    EmailService.GetIMAP()
      .then((s) => setConfigured(s.configured && s.hasPassword))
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
        const updated = sum.updated > 0 ? `, ${sum.updated} takip güncellendi` : "";
        setStatus(`${sum.scanned} e-posta tarandı, ${sum.detected} yanıt bulundu${updated}.`);
        if (sum.updated > 0) onUpdated();
        return Promise.all([EmailService.ResponseLog(8), EmailService.GetIMAP()])
          .then(([rows, s]) => {
            setResponses(rows ?? []);
            setConfigured(s.configured && s.hasPassword);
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
        <span className="truncate">E-posta yanıtları kapalı: Gelen Kutusu > "E-posta ile ekle" > IMAP bölümünden hesabını bağla.</span>
      </section>
    );
  }

  return (
    <section className="border-b border-grid bg-paper px-6 py-2">
      <div className="flex items-center gap-2.5">
        <Mail size={13} className="shrink-0 text-muted" />
        <span className="shrink-0 text-[13px] font-bold">E-posta yanıtları</span>
        {responses && responses.length > 0 && <span className="shrink-0 text-[12px] text-muted">son {responses.length}</span>}
        {status && <span className="truncate text-[12px] text-muted">{status}</span>}
        {error && <span className="selectable truncate text-[12px] text-risk">{error}</span>}
        <Button size="sm" variant="outline" className="ml-auto" disabled={busy} onClick={scan}>
          {busy ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
          Yanıtları tara
        </Button>
      </div>
      {configured !== false && responses && responses.length === 0 && (
        <p className="mt-1.5 text-[12px] text-muted">
          Henüz başvuru yanıtı bulunamadı. Tarama son 30 gündeki e-postalara bakar; Mülakat, Teklif ve Reddedildi yanıtları takibi otomatik günceller.
        </p>
      )}
      {responses && responses.length > 0 && (
        <ul className="scroll-thin mt-1.5 max-h-[132px] overflow-auto border-y border-grid">
          {responses.map((r) => (
            <li
              key={r.messageId}
              className="grid grid-cols-[72px_minmax(0,1fr)_auto] items-center gap-x-2.5 border-b border-grid/70 px-1 py-1.5 text-[12px] last:border-b-0"
            >
              <Badge tone={kindTones[r.kind] ?? "outline"}>{kindLabels[r.kind] ?? r.kind}</Badge>
              <span className="flex min-w-0 items-baseline gap-2.5">
                <span className="shrink-0 truncate font-semibold">
                  {r.jobId > 0 ? [r.company, r.jobTitle].filter(Boolean).join(" · ") : "Eşleşmemiş yanıt"}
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
