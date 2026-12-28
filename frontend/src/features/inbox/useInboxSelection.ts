import { useCallback, useEffect, useMemo, useRef, type Dispatch, type MutableRefObject, type RefObject, type SetStateAction } from "react";
import type { model } from "../../lib/api";
import { topDialog } from "../../components/ui/dialog";
import type { JobListHandle } from "./JobList";

/** The user types in the job detail or has one of its dialogs open. */
function detailInUse(): boolean {
  const detail = document.querySelector("[data-job-detail]");
  if (!detail) return false;
  const el = document.activeElement;
  return (!!el?.matches("input, textarea, select") && detail.contains(el)) || detail.contains(topDialog() ?? null);
}

interface Args {
  items: model.JobSummary[];
  itemsFilter: model.JobFilter | null;
  selectedId: number | null;
  setSelectedId: Dispatch<SetStateAction<number | null>>;
  beforeJump: model.JobFilter | null;
  jumped: MutableRefObject<number | null>;
  jumping: MutableRefObject<boolean>;
  listRef: RefObject<JobListHandle>;
}

/** Keeps a valid selected row and moves it up and down. */
export function useInboxSelection({ items, itemsFilter, selectedId, setSelectedId, beforeJump, jumped, jumping, listRef }: Args) {
  // Keep a valid selection: first row by default, or the row that took the
  // place of a job that left the list (hidden / filtered out).
  const lastIndex = useRef(0);
  const listedFilter = useRef(itemsFilter);
  useEffect(() => {
    if (jumping.current) {
      if (selectedId !== jumped.current) return setSelectedId(jumped.current);
      jumping.current = false;
    }
    if (beforeJump && selectedId === jumped.current && !items.some((j) => j.id === selectedId)) return;
    const idx = items.findIndex((j) => j.id === selectedId);
    // Results of another filter start at the top, or at the open job if they have it.
    if (listedFilter.current !== itemsFilter) {
      listedFilter.current = itemsFilter;
      lastIndex.current = 0;
      listRef.current?.scrollToIndex(Math.max(0, idx));
    }
    if (idx >= 0) {
      lastIndex.current = idx;
      return;
    }
    // A background reload must not take the job away under the user's hands.
    if (selectedId !== null && detailInUse()) return;
    if (items.length === 0) {
      setSelectedId(null);
      return;
    }
    const next = items[Math.min(lastIndex.current, items.length - 1)];
    setSelectedId(next.id);
  }, [items, itemsFilter, selectedId, beforeJump]);

  const selectedIndex = useMemo(() => items.findIndex((j) => j.id === selectedId), [items, selectedId]);
  const selected = selectedIndex >= 0 ? items[selectedIndex] : null;

  const move = useCallback(
    (delta: number) => {
      if (items.length === 0) return;
      const i = Math.max(0, Math.min(items.length - 1, (selectedIndex < 0 ? -1 : selectedIndex) + delta));
      setSelectedId(items[i].id);
      lastIndex.current = i;
      listRef.current?.scrollToIndex(i);
      listRef.current?.focus();
    },
    [items, selectedIndex],
  );

  return { selected, move };
}
