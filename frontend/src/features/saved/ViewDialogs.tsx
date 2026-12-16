import { useEffect, useState } from "react";
import { SavedSearchService, model } from "../../lib/api";
import { Button } from "../../components/ui/button";
import { Dialog } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { errText } from "../../lib/errors";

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
  const [name, setName] = useState(initial);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (open) {
      setName(initial);
      setError("");
    }
  }, [open, initial]);

  const submit = () => {
    if (!name.trim() || busy) return;
    setBusy(true);
    onSubmit(name.trim())
      .then(onClose)
      .catch((e) => setError(errText(e)))
      .finally(() => setBusy(false));
  };

  return (
    <Dialog open={open} title={title} onClose={onClose} className="w-[420px]">
      <Input
        autoFocus
        value={name}
        onChange={(e) => setName(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && submit()}
        placeholder="Örn. İstanbul yazılım stajları"
        maxLength={80}
      />
      {hint && <p className="mt-2 text-[12px] text-muted">{hint}</p>}
      {error && <p className="mt-2 text-[12px] text-danger">{error}</p>}
      <div className="mt-3 flex justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          Vazgeç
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
  const [error, setError] = useState("");
  return (
    <Dialog open={view !== null} title="Görünümü sil" onClose={onClose} className="w-[400px]">
      <p className="text-[13px]">
        “{view?.name}” görünümü silinsin mi? İlanlar silinmez, yalnız kayıtlı filtre kalkar.
      </p>
      {error && <p className="mt-2 text-[12px] text-danger">{error}</p>}
      <div className="mt-3 flex justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          Vazgeç
        </Button>
        <Button
          variant="danger"
          onClick={() =>
            view &&
            SavedSearchService.Delete(view.id)
              .then(() => {
                onDeleted(view.id);
                onClose();
              })
              .catch((e) => setError(errText(e)))
          }
        >
          Sil
        </Button>
      </div>
    </Dialog>
  );
}
