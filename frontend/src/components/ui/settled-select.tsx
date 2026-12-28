import { useEffect, useRef, useState } from "react";
import { Select, type SelectOption } from "./select";

interface Props {
  value: string;
  options: SelectOption[];
  "aria-label": string;
  className?: string;
  /** Stores the choice; the control shows it until this settles. */
  onCommit: (value: string) => void | Promise<unknown>;
}

/** How long the arrow keys rest before the choice counts. */
export const settleMs = 700;

/**
 * A select whose choice is stored at once. The arrow keys change a closed select
 * on every press, so a choice made by keyboard is stored when the user stops or
 * leaves: the values passed on the way were never meant.
 */
export function SettledSelect({ value, options, onCommit, "aria-label": label, className }: Props) {
  const [shown, setShown] = useState<string | null>(null);
  const waiting = useRef<string | null>(null);
  const timer = useRef(0);
  const byKey = useRef(false);

  // The choice on its way to the store: until it is there, value is the old one.
  const sent = useRef<string | null>(null);
  const queue = useRef<Promise<unknown>>(Promise.resolve());

  const commit = () => {
    window.clearTimeout(timer.current);
    const v = waiting.current;
    waiting.current = null;
    if (v === null) return;
    if (v === (sent.current ?? value)) {
      if (sent.current === null) setShown(null);
      return;
    }
    sent.current = v;
    const mine: Promise<unknown> = queue.current
      .then(() => onCommit(v))
      .catch(() => undefined)
      .then(() => {
        if (queue.current !== mine) return; // another choice follows
        sent.current = null;
        if (waiting.current === null) setShown(null);
      });
    queue.current = mine;
  };
  const latest = useRef(commit);
  latest.current = commit;
  useEffect(() => () => latest.current(), []); // closed before the time was up

  return (
    <Select
      value={shown ?? value}
      options={options}
      aria-label={label}
      className={className}
      onPointerDown={() => (byKey.current = false)}
      onKeyDown={(e) => {
        byKey.current = true;
        if (e.key === "Enter") commit();
      }}
      onBlur={commit}
      onValueChange={(v) => {
        waiting.current = v;
        setShown(v);
        window.clearTimeout(timer.current);
        if (byKey.current) timer.current = window.setTimeout(() => latest.current(), settleMs);
        else commit();
      }}
    />
  );
}
