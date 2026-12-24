import { useCallback, useEffect, useRef, useState } from "react";
import { JobService, model } from "../../lib/api";
import { errText } from "../../lib/errors";

const PAGE = 200;
/** The store returns at most this many rows per call. */
const MAX_PAGE = 500;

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
 * many rows as were loaded, so the list does not shrink under the selection;
 * loadMore appends the next page. Responses from an older filter
 * are discarded via a request sequence number.
 */
export function useJobs(filter: model.JobFilter): JobsState {
  const [items, setItems] = useState<model.JobSummary[]>([]);
  const [total, setTotal] = useState(0);
  const [facets, setFacets] = useState<model.Facets>(emptyFacets);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const seq = useRef(0);
  const loadingMore = useRef(false);
  const itemsRef = useRef(items);
  itemsRef.current = items;
  // Changes loadMore when a page was thrown away, so that the list asks again.
  const [discarded, setDiscarded] = useState(0);
  const loadedFilter = useRef<model.JobFilter | null>(null);
  const [itemsFilter, setItemsFilter] = useState<model.JobFilter | null>(null);

  const reload = useCallback(() => {
    const my = ++seq.current;
    setLoading(true);
    const want = loadedFilter.current === filter ? Math.max(PAGE, itemsRef.current.length) : PAGE;
    const fetchAll = async () => {
      const res = await JobService.ListJobs(filter, { offset: 0, limit: Math.min(want, MAX_PAGE) });
      const rows = new Map((res.items ?? []).map((j) => [j.id, j]));
      for (let off = MAX_PAGE; off < want && off < res.total && my === seq.current; off += MAX_PAGE) {
        const next = await JobService.ListJobs(filter, { offset: off, limit: Math.min(want - off, MAX_PAGE) });
        for (const j of next.items ?? []) rows.set(j.id, j);
      }
      return { ...res, items: [...rows.values()] };
    };
    fetchAll()
      .then((res) => {
        if (my !== seq.current) return;
        loadedFilter.current = filter;
        setItems(res.items);
        setItemsFilter(filter);
        setTotal(res.total);
        setFacets(res.facets);
        setError("");
      })
      .catch((e) => my === seq.current && setError(errText(e)))
      .finally(() => my === seq.current && setLoading(false));
  }, [filter]);

  useEffect(reload, [reload]);

  const loadMore = useCallback(() => {
    if (loadingMore.current || loadedFilter.current !== filter || itemsRef.current.length >= total) return;
    loadingMore.current = true;
    const my = seq.current;
    JobService.ListJobs(filter, { offset: itemsRef.current.length, limit: PAGE })
      .then((res) => {
        if (my !== seq.current) return;
        setItems((prev) => {
          const seen = new Set(prev.map((j) => j.id));
          return prev.concat((res.items ?? []).filter((j) => !seen.has(j.id)));
        });
        setTotal(res.total);
      })
      .catch((e) => my === seq.current && setError(errText(e)))
      .finally(() => {
        loadingMore.current = false;
        if (my !== seq.current) setDiscarded((n) => n + 1);
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filter, total, discarded]);

  const patch = useCallback((id: number, change: Partial<model.JobSummary> | null) => {
    setItems((prev) =>
      change === null ? prev.filter((j) => j.id !== id) : prev.map((j) => (j.id === id ? { ...j, ...change } : j)),
    );
    if (change === null) setTotal((t) => Math.max(0, t - 1));
  }, []);

  const counting = useRef(0);
  const recount = useCallback(() => {
    const my = seq.current;
    const mine = ++counting.current;
    JobService.ListJobs(filter, { offset: 0, limit: 1 })
      .then((res) => my === seq.current && mine === counting.current && setFacets(res.facets))
      .catch(() => {});
  }, [filter]);

  return { items, itemsFilter, total, facets, loading, error, loadMore, reload, patch, recount };
}
