import { useEffect, useRef, useState, type MutableRefObject } from "react";
import { errText } from "./errors";
import { useLatestRequest } from "./useLatestRequest";

interface DebouncedSave<V, S> {
  /** The draft being edited; captured when the effect runs, like the closures this hook replaces. */
  value: S;
  /** Snapshot of the draft for the baseline/sent comparison (the text itself, or JSON.stringify of it). */
  snapshot: string;
  /** The save call; the latest render's closure is used (it closes over deps such as jobId). */
  save: (value: S) => Promise<V | null>;
  /** Autosave delay in ms; each tab passes its own value. */
  delay: number;
  /** This draft's slot in the parent's registry (e.g. "cv"); stable across remounts, so a remounted tab clears its predecessor's waiting save. */
  slot: string;
  /** The parent's registry of saves still waiting for their debounce; it runs them when the screen closes. */
  pending: MutableRefObject<Map<string, () => Promise<unknown>>>;
  /** Applied with the server view of a successful save. */
  onSaved: (v: V) => void;
  /** Extra effect deps (e.g. jobId). */
  deps?: readonly unknown[];
}

/**
 * Debounced autosave of one draft — the machine LetterTab, AnswersTab and CvTab
 * each used to copy. After `delay` ms without edits the draft is saved; a newer
 * edit supersedes an in-flight save (seq guard), a failed save leaves the draft
 * dirty so the next edit re-saves, and the parent's `pending` registry lets the
 * screen flush the waiting save when it closes or renders (PDF, folder).
 *
 * Two snapshots skip no-op work: `baseline` is the last stored one, `sent` the
 * newest one handed to the server (maybe not stored yet). An effect whose
 * snapshot matches both does nothing; one that matches only `sent` (the previous
 * save failed or was superseded) saves again.
 *
 * Load-bearing assumption: the parent renders the screen with key={jobId}, so
 * switching jobs remounts it entirely and an old instance's refs can never
 * touch the new job. The flush closure reads saveRef.current at call time,
 * which is only safe under that remount guarantee — if the key is ever removed
 * or this hook is reused with a changing jobId, a parent flush could write the
 * old job's draft into the new one.
 */
export function useDebouncedSave<V, S>({ value, snapshot, save, delay, slot, pending, onSaved, deps = [] }: DebouncedSave<V, S>) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const baseline = useRef(snapshot);
  const sent = useRef(snapshot); // the newest snapshot given to the server, maybe not stored yet
  const { begin } = useLatestRequest();
  const saveRef = useRef(save);
  saveRef.current = save;
  const onSavedRef = useRef(onSaved);
  onSavedRef.current = onSaved;

  useEffect(() => {
    // Supersede this slot's previous waiting save (also clears a stale one
    // left by a previous instance when the tab remounts, e.g. regeneration).
    pending.current.delete(slot);
    if (snapshot === baseline.current && snapshot === sent.current) return;
    const flush = () => saveRef.current(value);
    pending.current.set(slot, flush);
    const timer = setTimeout(() => {
      const isLatest = begin();
      sent.current = snapshot;
      setSaving(true);
      saveRef
        .current(value)
        .then((v) => {
          if (!isLatest() || !v) return;
          baseline.current = snapshot;
          if (pending.current.get(slot) === flush) pending.current.delete(slot);
          setError("");
          onSavedRef.current(v);
        })
        .catch((e) => isLatest() && setError(errText(e)))
        .finally(() => isLatest() && setSaving(false));
    }, delay);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [snapshot, slot, ...deps]);

  // Dirty against the last stored snapshot (render-time read, as the tabs did).
  const dirty = snapshot !== baseline.current;
  return { saving, error, setError, dirty };
}
