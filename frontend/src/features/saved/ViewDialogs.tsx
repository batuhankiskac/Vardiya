import { useEffect, useState } from "react";
import { SavedSearchService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { useT } from "../../i18n";

interface NameProps {
  open: boolean;
  title: string;
  initial: string;
  submitLabel: string;
  onClose: () => void;
  onSubmit: (name: string) => Promise<void>;
  hint?: string;
}

/** Asks for a view name (save and rename share it). */
export function NameDialog({ open, title, initial, submitLabel, onClose, onSubmit, hint }: NameProps) {
  const t = useT();
  const [name, setName] = useState(initial);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const req = useLatestRequest(); // a late answer must not close the dialog opened again meanwhile
  useEffect(() => {
    req.invalidate();
    setBusy(false);
    if (open) {
      setName(initial);
      setError("");
    }
  }, [open, initial, req]);

  const submit = () => {
    if (!name.trim() || busy) return;
    const isLatest = req.begin();
    setBusy(true);
    onSubmit(name.trim())
      .then(() => isLatest() && onClose())
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setBusy(false));
  };

  return (
    <Dialog open={open} title={title} onClose={onClose} className="w-[420px]">
      <Input
        autoFocus
        value={name}
        onChange={(e) => setName(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && submit()}
        placeholder={t("saved.name.placeholder")}
        maxLength={80}
      />
      {hint && <p className="mt-2 text-[12px] text-muted">{hint}</p>}
      {error && <p className="mt-2 text-[13px] text-risk">{error}</p>}
      <div className="mt-3 flex justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          {t("common.cancel")}
        </Button>
        <Button variant="primary" disabled={!name.trim() || busy} onClick={submit}>
          {submitLabel}
        </Button>
      </div>
    </Dialog>
  );
}

interface DeleteProps {
  view: model.SavedSearch | null;
  onClose: () => void;
  onDeleted: (id: number) => void;
}

export function DeleteViewDialog({ view, onClose, onDeleted }: DeleteProps) {
  const t = useT();
  const [error, setError] = useState("");
  const req = useLatestRequest();
  useEffect(() => {
    req.invalidate();
    setError("");
  }, [view, req]);
  return (
    <Dialog open={view !== null} title={t("saved.delete.title")} onClose={onClose} className="w-[400px]">
      <p className="text-[13px]">
        {t("saved.delete.confirm", { name: view?.name ?? "" })}
      </p>
      {error && <p className="mt-2 text-[13px] text-risk">{error}</p>}
      <div className="mt-3 flex justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          {t("common.cancel")}
        </Button>
        <Button
          variant="danger"
          onClick={() => {
            if (!view) return;
            const isLatest = req.begin();
            SavedSearchService.Delete(view.id)
              .then(() => {
                onDeleted(view.id);
                if (isLatest()) onClose();
              })
              .catch((e) => isLatest() && setError(errText(e)));
          }}
        >
          {t("common.delete")}
        </Button>
      </div>
    </Dialog>
  );
}
