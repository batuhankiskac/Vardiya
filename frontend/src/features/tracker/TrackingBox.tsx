import { useEffect, useRef, useState } from "react";
import { Check } from "lucide-react";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { useT } from "../../i18n";
import { DateTimeSelect } from "./DateFields";
import { SettledSelect } from "../../components/ui/settled-select";
import { stateLabels } from "../../lib/labels";
import { errText } from "../../lib/errors";
import { inJobOrder } from "../../lib/jobQueue";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { toast } from "../../lib/toast";
import { formatDeadlineDate, formatDateTime } from "../../lib/format";
import { JobService, TrackerService, UserStateEnum, type TrackingInfo } from "./api";
import { deadlineFromInput, deadlineToInput, fromLocalInput, toLocalInput } from "./time";

/** Triage states from the generated model.UserState enum (Go: internal/model), in declaration order with "hidden" moved last — the display policy that keeps the destructive action at the bottom of the picker. A Go state change reaches this list on the next bindings/vocab regeneration instead of silently drifting. */
const stateValues = [...Object.values(UserStateEnum).filter((v) => v !== "" && v !== UserStateEnum.StateHidden), UserStateEnum.StateHidden];

interface Props {
  jobId: number;
  /** Full editor (deadline, contact, history) for the tracker drawer; compact in the inbox. */
  full?: boolean;
  /** The job state the parent knows; a change made elsewhere reloads the box. */
  state?: string;
  /** The state changed: parents refresh their lists. */
  onChanged?: () => void;
}

/** The inbox and the tracker can show the same job; a save in one box reloads the other. */
export const CHANGED = "vardiya:tracking-changed";

type Field = keyof Parameters<typeof TrackerService.SaveTracking>[1];

/** Tracking fields of one job; backed by TrackerService (same data in inbox and tracker). */
export function TrackingBox({ jobId, full, state, onChanged }: Props) {
  const t = useT();
  const stateOptions = stateValues.map((v) => ({ value: v, label: stateLabels[v] }));
  const [info, setInfo] = useState<TrackingInfo | null>(null);
  const [notes, setNotes] = useState("");
  const [action, setAction] = useState("");
  const [actionAt, setActionAt] = useState("");
  const [contact, setContact] = useState("");
  const [deadline, setDeadline] = useState("");
  const [dirty, setDirty] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  // Edit counter and the count the server has: a reload never replaces unsaved text.
  // The counter is a latest-request turn: every edit invalidates in-flight loads,
  // and a save compares the turn it started at (version()).
  const edits = useLatestRequest();
  const savedRev = useRef(0);
  const sentRev = useRef(0); // the count of the last save, finished or not
  // Fields the user changed here: only these are written, the rest keep the stored value.
  const edited = useRef(new Set<Field>());

  const load = (keepFields = false) => {
    const unchanged = edits.current();
    return TrackerService.GetTracking(jobId)
      .then((tr) => {
        setInfo(tr);
        setError("");
        if (keepFields || !unchanged() || edits.version() !== savedRev.current) return;
        setNotes(tr.notes);
        setAction(tr.nextAction);
        setActionAt(toLocalInput(tr.nextActionAt));
        setContact(tr.contact);
        setDeadline(deadlineToInput(tr.deadlineAt));
        setDirty(false);
      })
      .catch((e) => setError(errText(e)));
  };

  useEffect(() => {
    setInfo(null);
    savedRev.current = edits.version();
    edited.current.clear();
    load();
    // After a save of its own the fields stay: the stored text is trimmed, and the
    // user may have paused behind a space.
    const onOther = (e: Event) => (e as CustomEvent).detail === jobId && void load(own.current);
    window.addEventListener(CHANGED, onOther);
    return () => window.removeEventListener(CHANGED, onOther);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [jobId]);

  useEffect(() => {
    if (info && state && state !== info.state) load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state]);

  const edit = <T,>(field: Field, set: (v: T) => void) => (v: T) => {
    set(v);
    edited.current.add(field);
    edits.invalidate();
    setDirty(true);
    setSaved(false);
  };

  const gone = useRef(false);
  const own = useRef(false); // the CHANGED event on its way is from this box
  const queue = useRef<Promise<unknown>>(Promise.resolve()); // one save after the other
  const save = () => {
    if (!dirty || edits.version() === sentRev.current) return;
    const at = edits.version();
    sentRev.current = at;
    const has = (f: Field) => edited.current.has(f);
    const [n, a, c] = [has("notes"), has("nextAction"), has("contact")];
    const [aa, d] = [has("nextActionAt"), has("deadlineAt")];
    queue.current = queue.current
      .then(() => TrackerService.GetTracking(jobId))
      .then((cur) =>
        TrackerService.SaveTracking(jobId, {
          notes: n ? notes : cur.notes,
          nextAction: a ? action : cur.nextAction,
          nextActionAt: aa ? fromLocalInput(actionAt) : cur.nextActionAt,
          contact: c ? contact : cur.contact,
          deadlineAt: d ? deadlineFromInput(deadline) : cur.deadlineAt,
        }),
      )
      .then(() => {
        savedRev.current = at;
        if (at === edits.version()) {
          edited.current.clear();
          setDirty(false);
          setSaved(true);
        }
        onChanged?.();
        own.current = true;
        window.dispatchEvent(new CustomEvent(CHANGED, { detail: jobId }));
        own.current = false;
      })
      .catch((e) => {
        sentRev.current = savedRev.current;
        if (gone.current) toast(errText(e), "error");
        else setError(errText(e));
      });
  };

  // The box can go away while the user types (a reload dropped the job): no blur comes then.
  const saveRef = useRef(save);
  saveRef.current = save;
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
      if (edits.version() !== savedRev.current && edits.version() !== sentRev.current) saveRef.current();
    };
  }, []);

  // Quitting the app gives no blur either.
  useEffect(() => {
    if (!dirty) return;
    const timer = setTimeout(() => saveRef.current(), 800);
    return () => clearTimeout(timer);
  }, [dirty, notes, action, actionAt, contact, deadline]);

  const setState = (state: string) =>
    inJobOrder(jobId, () => JobService.SetUserState(jobId, state as never))
      .then(() => {
        onChanged?.();
        window.dispatchEvent(new CustomEvent(CHANGED, { detail: jobId }));
        return load();
      })
      .catch((e) => (gone.current ? toast(errText(e), "error") : setError(errText(e))));

  if (!info) return <div className={error ? "text-[13px] text-risk" : "text-[13px] text-muted"}>{error || t("common.loading")}</div>;

  const label = "mb-0.5 block text-[12px] font-semibold text-muted";
  return (
    <div className="space-y-2.5" onBlur={save}>
      <div>
        <span className={label}>{t("tracker.box.state")}</span>
        <SettledSelect aria-label={t("tracker.box.state")} value={info.state} options={stateOptions} onCommit={setState} />
      </div>
      <div className="flex flex-wrap gap-2">
        <div className="min-w-44 flex-1">
          <span className={label}>{t("tracker.box.nextAction")}</span>
          <Input aria-label={t("tracker.box.nextAction")} value={action} placeholder={t("tracker.box.nextActionPlaceholder")} onChange={(e) => edit("nextAction", setAction)(e.target.value)} />
        </div>
        <div>
          <span className={label}>{t("tracker.box.when")}</span>
          <DateTimeSelect value={actionAt} onChange={edit("nextActionAt", setActionAt)} label={t("tracker.box.when")} />
        </div>
      </div>
      {full && (
        <div className="flex flex-wrap gap-2">
          <div>
            <span className={label}>
              {t("tracker.box.deadline")}
              {!info.deadlineAt && info.extractedDeadline ? ` ${t("tracker.box.fromPosting", { date: formatDeadlineDate(info.extractedDeadline) })}` : ""}
            </span>
            <DateTimeSelect value={deadline} onChange={edit("deadlineAt", setDeadline)} label={t("tracker.box.deadline")} />
          </div>
          <div className="min-w-44 flex-1">
            <span className={label}>{t("tracker.box.contact")}</span>
            <Input value={contact} placeholder={t("tracker.box.contactPlaceholder")} onChange={(e) => edit("contact", setContact)(e.target.value)} />
          </div>
        </div>
      )}
      <div>
        <span className={label}>{t("tracker.box.notes")}</span>
        <textarea
          value={notes}
          rows={full ? 6 : 3}
          placeholder={t("tracker.box.notesPlaceholder")}
          onChange={(e) => edit("notes", setNotes)(e.target.value)}
          className="selectable w-full resize-y rounded-sm border border-grid-strong/70 bg-field px-2 py-1.5 text-[13px] placeholder:text-subtle focus:border-lacivert"
        />
      </div>
      <div className="flex items-center gap-2">
        <Button size="sm" variant="outline" disabled={!dirty} onClick={save}>
          {t("common.save")}
        </Button>
        {saved && !dirty && (
          <span className="flex items-center gap-1 text-[12px] text-ok">
            <Check size={12} /> {t("common.saved")}
          </span>
        )}
        {error && <span className="text-[12px] text-risk selectable">{error}</span>}
      </div>
      {full && (info.history ?? []).length > 0 && (
        <div>
          <span className={label}>{t("tracker.box.history")}</span>
          <ul className="text-[12px]">
            {[...(info.history ?? [])].reverse().map((h, i) => (
              <li key={i} className="grid grid-cols-[120px_1fr] gap-x-3 border-b border-grid py-1 last:border-b-0">
                <span className="text-muted">{formatDateTime(h.at)}</span>
                <span className="flex gap-1.5">
                  <span className="text-muted">{stateLabels[h.from] ?? h.from}</span>
                  <span aria-label={t("tracker.box.fromState")} className="text-subtle">
                    ›
                  </span>
                  <span>{stateLabels[h.to] ?? h.to}</span>
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
