import { useEffect, useState } from "react";
import { Check } from "lucide-react";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Select } from "../../components/ui/select";
import { stateLabels } from "../../lib/labels";
import { errText } from "../../lib/errors";
import { formatDate, formatDateTime } from "../../lib/format";
import { JobService, TrackerService, type TrackingInfo } from "./api";
import { fromLocalInput, toLocalInput } from "./time";

const stateOptions = ["new", "saved", "preparing", "applied", "interview", "offer", "rejected", "hidden"].map((v) => ({
  value: v,
  label: stateLabels[v],
}));

interface Props {
  jobId: number;
  /** Full editor (deadline, contact, history) for the tracker drawer; compact in the inbox. */
  full?: boolean;
  /** The state changed: parents refresh their lists. */
  onChanged?: () => void;
}

/** Tracking fields of one job; backed by TrackerService (same data in inbox and tracker). */
export function TrackingBox({ jobId, full, onChanged }: Props) {
  const [info, setInfo] = useState<TrackingInfo | null>(null);
  const [notes, setNotes] = useState("");
  const [action, setAction] = useState("");
  const [actionAt, setActionAt] = useState("");
  const [contact, setContact] = useState("");
  const [deadline, setDeadline] = useState("");
  const [dirty, setDirty] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  const load = () =>
    TrackerService.GetTracking(jobId)
      .then((t) => {
        setInfo(t);
        setNotes(t.notes);
        setAction(t.nextAction);
        setActionAt(toLocalInput(t.nextActionAt));
        setContact(t.contact);
        setDeadline(toLocalInput(t.deadlineAt));
        setDirty(false);
        setError("");
      })
      .catch((e) => setError(errText(e)));

  useEffect(() => {
    setInfo(null);
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [jobId]);

  const edit = <T,>(set: (v: T) => void) => (v: T) => {
    set(v);
    setDirty(true);
    setSaved(false);
  };

  const save = () => {
    if (!dirty) return;
    TrackerService.SaveTracking(jobId, {
      notes,
      nextAction: action,
      nextActionAt: fromLocalInput(actionAt),
      contact,
      deadlineAt: fromLocalInput(deadline),
    })
      .then(() => {
        setDirty(false);
        setSaved(true);
        onChanged?.();
        return load();
      })
      .catch((e) => setError(errText(e)));
  };

  const setState = (state: string) =>
    JobService.SetUserState(jobId, state as never)
      .then(() => {
        onChanged?.();
        return load();
      })
      .catch((e) => setError(errText(e)));

  if (!info) return <div className="text-[12px] text-subtle">{error || "Yükleniyor…"}</div>;

  const label = "mb-0.5 block text-[11px] text-subtle";
  return (
    <div className="space-y-2.5" onBlur={save}>
      <div>
        <span className={label}>Durum</span>
        <Select value={info.state} options={stateOptions} onValueChange={setState} />
      </div>
      <div className="grid grid-cols-[1fr_auto] gap-2">
        <div>
          <span className={label}>Sonraki adım</span>
          <Input value={action} placeholder="ör. Mülakat, teknik görev" onChange={(e) => edit(setAction)(e.target.value)} />
        </div>
        <div>
          <span className={label}>Ne zaman</span>
          <Input type="datetime-local" value={actionAt} onChange={(e) => edit(setActionAt)(e.target.value)} />
        </div>
      </div>
      {full && (
        <div className="grid grid-cols-2 gap-2">
          <div>
            <span className={label}>
              Son başvuru{!info.deadlineAt && info.extractedDeadline ? ` (ilandan: ${formatDate(info.extractedDeadline)})` : ""}
            </span>
            <Input type="datetime-local" value={deadline} onChange={(e) => edit(setDeadline)(e.target.value)} />
          </div>
          <div>
            <span className={label}>Kişi</span>
            <Input value={contact} placeholder="ör. Ayşe H., İK" onChange={(e) => edit(setContact)(e.target.value)} />
          </div>
        </div>
      )}
      <div>
        <span className={label}>Notlar</span>
        <textarea
          value={notes}
          rows={full ? 6 : 3}
          placeholder="Serbest notlar"
          onChange={(e) => edit(setNotes)(e.target.value)}
          className="selectable w-full resize-y rounded-md border border-border bg-elevated px-2 py-1.5 text-[13px] outline-none placeholder:text-subtle focus:border-accent focus:ring-2 focus:ring-accent/20"
        />
      </div>
      <div className="flex items-center gap-2">
        <Button size="sm" variant="outline" disabled={!dirty} onClick={save}>
          Kaydet
        </Button>
        {saved && !dirty && (
          <span className="flex items-center gap-1 text-[11px] text-success">
            <Check size={12} /> Kaydedildi
          </span>
        )}
        {error && <span className="text-[11px] text-danger">{error}</span>}
      </div>
      {full && (info.history ?? []).length > 0 && (
        <div>
          <span className={label}>Geçmiş</span>
          <ul className="space-y-0.5 text-[12px] text-muted">
            {[...(info.history ?? [])].reverse().map((h, i) => (
              <li key={i}>
                <span className="text-subtle">{formatDateTime(h.at)}</span> · {stateLabels[h.from] ?? h.from} → {stateLabels[h.to] ?? h.to}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
