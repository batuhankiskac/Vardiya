import { useEffect, useRef, useState } from "react";
import { Select, type SelectOption } from "./select";

interface Props {
  value: string;
  options: SelectOption[];
  /** Stores the choice; the control shows it until this settles. */
  onCommit: (value: string) => void | Promise<unknown>;
}

const settleMs = 700;

/**
 * A select whose choice is stored at once. The arrow keys change a closed select
 * on every press, so a choice made by keyboard is stored when the user stops or
 * leaves: the values passed on the way were never meant.
 */
export function SettledSelect({ value, options, onCommit }: Props) {
  const [shown, setShown] = useState<string | null>(null);
  const waiting = useRef<string | null>(null);
  const timer = useRef(0);
  const byKey = useRef(false);

  const commit = () => {
    window.clearTimeout(timer.current);
    const v = waiting.current;
    waiting.current = null;
    if (v === null) return;
    const done = () => waiting.current === null && setShown(null);
    if (v === value) done();
    else void Promise.resolve(onCommit(v)).finally(done);
  };
  const latest = useRef(commit);
  latest.current = commit;
  useEffect(() => () => latest.current(), []); // closed before the time was up

  return (
    <Select
      value={shown ?? value}
      options={options}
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
