import { useCallback, useEffect, useRef, useState } from "react";
import { SavedSearchService, model } from "../../lib/api";
import { useCommand } from "../../lib/commands";
import { useReturn } from "../../lib/useReturn";

/**
 * The saved inbox views with live counts. They refresh when views change,
 * when `tick` changes (a fetch or extraction finished, so counts moved) and
 * once a minute. The view the user is currently looking at is marked viewed
 * before counting, so its "new" badge never lights up under their eyes. A hidden
 * window shows nobody anything, and on the return the badge first tells what came.
 */
export function useSavedSearches(activeId: number | null, watching: boolean, tick: string) {
  const [views, setViews] = useState<model.SavedSearch[]>([]);
  const activeRef = useRef({ activeId, watching });
  activeRef.current = { activeId, watching };

  const refresh = useCallback(async (mark = true) => {
    try {
      const { activeId: id, watching: w } = activeRef.current;
      if (mark && id != null && w && document.visibilityState === "visible") await SavedSearchService.MarkViewed(id).catch(() => {});
      const list = await SavedSearchService.List();
      setViews(list ?? []);
    } catch {
      /* the nav simply keeps its last state */
    }
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh, tick]);
  useEffect(() => {
    const t = setInterval(() => refresh(), 60_000);
    return () => clearInterval(t);
  }, [refresh]);
  useReturn(true, () => refresh(false));
  useCommand("saved-searches-changed", () => void refresh());

  return { views, refresh };
}
