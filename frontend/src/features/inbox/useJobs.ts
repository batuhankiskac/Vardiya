import { useCallback, useEffect, useRef, useState } from "react";
import { JobService, model } from "../../lib/api";
import { errText } from "../../lib/errors";
import { useLatestRequest } from "../../lib/useLatestRequest";
import { maxPageSize } from "../../lib/vocab.generated";

const PAGE = 200;
/** How many more rows a reload reads to find the open job. */
const SEARCH = 2000;

const emptyFacets: model.Facets = { types: [], remote: [], cities: [], countries: [], companies: [], sources: [], states: [], roles: [] };

export interface JobsState {
  items: model.JobSummary[];
  /** The filter the items belong to; null before the first answer. */
  itemsFilter: model.JobFilter | null;
  total: number;
  facets: model.Facets;
  loading: boolean;
  error: string;
  loadMore: () => void;
  reload: () => void;
  /** Optimistically patch or drop rows after a user-state change. */
  patch: (id: number, change: Partial<model.JobSummary> | null) => void;
  /** Fetch only the counts beside the list again. */
  recount: () => void;
}

/**
 * Paged job list for a filter. A new filter loads page 0; reload refetches as
 * many rows as were loaded, and further ones until it has the open job again, so
 * that newer jobs cannot push it out of the list and open another one;
 * loadMore appends the next page. Responses from an older filter
 * are discarded via a request sequence number.
 */
export function useJobs(filter: model.JobFilter, selectedId: number | null = null): JobsState {
  const [items, setItems] = useState<model.JobSummary[]>([]);
  const [total, setTotal] = useState(0);
  const [facets, setFacets] = useState<model.Facets>(emptyFacets);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  // Responses from an older filter are discarded via a request sequence number.
  const listReq = useLatestRequest();
  const countReq = useLatestRequest();
  const loadingMore = useRef(false);
  const itemsRef = useRef(items);
  itemsRef.current = items;
  // Changes loadMore when a page was thrown away, so that the list asks again.
  const [discarded, setDiscarded] = useState(0);
  const loadedFilter = useRef<model.JobFilter | null>(null);
  const [itemsFilter, setItemsFilter] = useState<model.JobFilter | null>(null);

  const openJob = useRef(selectedId);
  openJob.current = selectedId;

  const reload = useCallback(() => {
    const isLatest = listReq.begin();
    setLoading(true);
    const want = loadedFilter.current === filter ? Math.max(PAGE, itemsRef.current.length) : PAGE;
    const same = loadedFilter.current === filter;
    // The search box was cleared: the job found by the search stays open.
    const cleared = !filter.query && !!loadedFilter.current?.query;
    // Asked again before each page: the user may open another job meanwhile. A job
    // that was just hidden is no longer in the list.
    const missing = (rows: Map<number, unknown>) => {
      const id = openJob.current;
      return (same || cleared) && id !== null && !rows.has(id) && itemsRef.current.some((j) => j.id === id);
    };
    const fetchAll = async () => {
      const res = await JobService.ListJobs(filter, { offset: 0, limit: Math.min(want, maxPageSize) });
      const rows = new Map((res.items ?? []).map((j) => [j.id, j]));
      let off = Math.min(want, maxPageSize);
      const more = async (limit: number) => {
        const next = await JobService.ListJobs(filter, { offset: off, limit });
        for (const j of next.items ?? []) rows.set(j.id, j);
        off += limit;
      };
      while (off < want && off < res.total && isLatest()) await more(Math.min(want - off, maxPageSize));
      while (missing(rows) && off < want + SEARCH && off < res.total && isLatest()) await more(maxPageSize);
      return { ...res, items: [...rows.values()] };
    };
    fetchAll()
      .then((res) => {
        if (!isLatest()) return;
        loadedFilter.current = filter;
        setItems(res.items);
        setItemsFilter(filter);
        setTotal(res.total);
        setFacets(res.facets);
        setError("");
      })
      .catch((e) => isLatest() && setError(errText(e)))
      .finally(() => isLatest() && setLoading(false));
  }, [filter, listReq]);

  useEffect(reload, [reload]);

  const loadMore = useCallback(() => {
    if (loadingMore.current || loadedFilter.current !== filter || itemsRef.current.length >= total) return;
    loadingMore.current = true;
    // Piggybacks on the present turn: a reload that started meanwhile wins.
    const isCurrent = listReq.current();
    JobService.ListJobs(filter, { offset: itemsRef.current.length, limit: PAGE })
      .then((res) => {
        if (!isCurrent()) return;
        setItems((prev) => {
          const seen = new Set(prev.map((j) => j.id));
          return prev.concat((res.items ?? []).filter((j) => !seen.has(j.id)));
        });
        setTotal(res.total);
      })
      .catch((e) => isCurrent() && setError(errText(e)))
      .finally(() => {
        loadingMore.current = false;
        if (!isCurrent()) setDiscarded((n) => n + 1);
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filter, total, discarded, listReq]);

  const latestReload = useRef(reload);
  latestReload.current = reload;
  // A save that ends late calls the one of the render it began in, whose filter is over.
  const reloadNow = useCallback(() => latestReload.current(), []);
  const loadingRef = useRef(loading);
  loadingRef.current = loading;
  const patch = useCallback((id: number, change: Partial<model.JobSummary> | null) => {
    // Pressed twice while the first change was waiting: counted off once.
    const listed = itemsRef.current.some((j) => j.id === id);
    if (change === null) itemsRef.current = itemsRef.current.filter((j) => j.id !== id);
    setItems((prev) =>
      change === null ? prev.filter((j) => j.id !== id) : prev.map((j) => (j.id === id ? { ...j, ...change } : j)),
    );
    if (change === null && listed) setTotal((t) => Math.max(0, t - 1));
    // A list that was asked for before the change would undo it.
    if (loadingRef.current) latestReload.current();
  }, []);

  const recount = useCallback(() => {
    // The facets belong to the list's filter and to the newest count only.
    const listUnchanged = listReq.current();
    const isLatestCount = countReq.begin();
    JobService.ListJobs(filter, { offset: 0, limit: 1 })
      .then((res) => listUnchanged() && isLatestCount() && setFacets(res.facets))
      .catch(() => {});
  }, [filter, listReq, countReq]);
  const latestRecount = useRef(recount);
  latestRecount.current = recount;
  const recountNow = useCallback(() => latestRecount.current(), []);

  return { items, itemsFilter, total, facets, loading, error, loadMore, reload: reloadNow, patch, recount: recountNow };
}
