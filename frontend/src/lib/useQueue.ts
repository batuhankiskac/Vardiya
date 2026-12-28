import { useCallback, useRef, useState } from "react";

/**
 * Runs saves one after the other. Two sent at once are stored in any order: while the
 * database is busy they wait for its one connection, and the older may get it last.
 */
export function useQueue() {
  const last = useRef<Promise<unknown>>(Promise.resolve());
  return useCallback(<T>(job: () => Promise<T>): Promise<T> => {
    const mine = last.current.then(job);
    last.current = mine.catch(() => undefined);
    return mine;
  }, []);
}

/**
 * A setting stored at every change: shown at once, saved in order, and back to what is
 * stored when the last save fails. `loaded` takes the value read at the start; `ready` says it was.
 */
export function useStoredValue<T>(initial: T, store: (v: T) => Promise<unknown>, onError: (e: unknown) => void) {
  const [value, setValue] = useState(initial);
  const stored = useRef(initial);
  const changes = useRef(0);
  const [ready, setReady] = useState(false);
  const queue = useQueue();
  const loaded = useCallback((v: T) => {
    setReady(true);
    if (changes.current > 0) return; // the user was faster
    stored.current = v;
    setValue(v);
  }, []);
  const change = (v: T) => {
    const my = ++changes.current;
    setValue(v);
    queue(() => store(v)).then(
      () => (stored.current = v),
      (e) => {
        if (my === changes.current) setValue(stored.current);
        onError(e);
      },
    );
  };
  return { value, change, loaded, ready };
}
