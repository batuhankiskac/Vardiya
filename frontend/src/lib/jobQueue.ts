const last = new Map<number, Promise<unknown>>();

/**
 * Stores changes of the state of one job one after the other, whichever screen they come
 * from: two sent at once are stored in any order (see useQueue).
 */
export function inJobOrder<T>(id: number, change: () => Promise<T>): Promise<T> {
  const mine = (last.get(id) ?? Promise.resolve()).then(change);
  const done = mine
    .catch(() => undefined)
    .then(() => {
      if (last.get(id) === done) last.delete(id);
    });
  last.set(id, done);
  return mine;
}
