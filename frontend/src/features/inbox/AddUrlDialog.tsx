import { useState } from "react";
import { Loader2 } from "lucide-react";
import { PipelineService, type AddResult } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { useT } from "../../i18n";

interface Props {
  open: boolean;
  onClose: () => void;
  onAdded: (jobId: number, title: string) => void;
  /** A page finished loading after the dialog was cancelled: refresh the list only. */
  onLate: () => void;
}

/** "URL ile ekle": paste any job URL; the page is fetched and extracted. */
export function AddUrlDialog({ open, onClose, onAdded, onLate }: Props) {
  const t = useT();
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<AddResult | null>(null);

  const req = useLatestRequest(); // ignores the result of a cancelled request

  const close = () => {
    req.invalidate();
    setBusy(false);
    setUrl("");
    setError("");
    setResult(null);
    onClose();
  };

  const submit = () => {
    if (!url.trim() || busy) return;
    const isLatest = req.begin();
    setBusy(true);
    setError("");
    PipelineService.AddByURL(url.trim())
      .then((r) => {
        if (!isLatest()) return onLate();
        setResult(r);
        onAdded(r.jobId, r.title);
      })
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setBusy(false));
  };

  return (
    <Dialog open={open} title={t("inbox.addUrl.title")} onClose={close}>
      {result ? (
        <div className="space-y-3 text-[13px]">
          <div>
            <div className="font-semibold">{result.title}</div>
            <div className="text-muted">{result.company}</div>
          </div>
          <ul className="list-disc space-y-0.5 pl-4 text-[12px] text-muted">
            <li>{result.created ? t("inbox.addUrl.added") : t("inbox.addUrl.existing")}</li>
            <li>{result.fromJsonLd ? t("inbox.addUrl.jsonLd") : t("inbox.addUrl.pageText")}</li>
            <li>{result.queued ? t("inbox.addUrl.queued") : t("inbox.addUrl.notQueued")}</li>
          </ul>
          {result.warning && <div className="text-[12px] text-warning">{result.warning}</div>}
          <div className="flex justify-end">
            <Button variant="primary" onClick={close}>
              {t("inbox.addUrl.done")}
            </Button>
          </div>
        </div>
      ) : (
        <div className="space-y-3">
          <p className="text-[12px] text-muted">
            {t("inbox.addUrl.hint")}
          </p>
          <Input aria-label={t("inbox.addUrl.hint")} autoFocus
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && submit()}
            placeholder="https://…"
            spellCheck={false}
          />
          {error && <div className="text-[13px] text-risk">{error}</div>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              {t("common.cancel")}
            </Button>
            <Button variant="primary" disabled={busy || !url.trim()} onClick={submit}>
              {busy && <Loader2 size={13} className="animate-spin" />}
              {t("common.add")}
            </Button>
          </div>
        </div>
      )}
    </Dialog>
  );
}
