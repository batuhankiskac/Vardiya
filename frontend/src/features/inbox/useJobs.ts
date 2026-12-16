import { useCallback, useEffect, useRef, useState } from "react";
import { JobService, model } from "../../lib/api";

const PAGE = 200;

const emptyFacets: model.Facets = { types: [], remote: [], cities: [], countries: [], companies: [], sources: [], states: [], roles: [] };

export interface JobsState {
  items: model.JobSummary[];
  total: number;
  facets: model.Facets;
  loading: boolean;
  error: string;
  loadMore: () => void;
  reload: () => void;
  /** Optimistically patch or drop rows after a user-state change. */
  patch: (id: number, change: Partial<model.JobSummary> | null) => void;
}

/**
 * Paged job list for a filter. Page 0 is (re)loaded whenever the filter
 * changes; loadMore appends the next page. Responses from an older filter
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

  const reload = useCallback(() => {
    const my = ++seq.current;
    setLoading(true);
    JobService.ListJobs(filter, { offset: 0, limit: PAGE })
      .then((res) => {
        if (my !== seq.current) return;
        setItems(res.items ?? []);
        setTotal(res.total);
        setFacets(res.facets);
        setError("");
      })
      .catch((e) => my === seq.current && setError(String(e)))
      .finally(() => my === seq.current && setLoading(false));
  }, [filter]);

  useEffect(reload, [reload]);

  const loadMore = useCallback(() => {
    if (loadingMore.current || itemsRef.current.length >= total) return;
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
      .finally(() => {
        loadingMore.current = false;
      });
  }, [filter, total]);

  const patch = useCallback((id: number, change: Partial<model.JobSummary> | null) => {
    setItems((prev) =>
      change === null ? prev.filter((j) => j.id !== id) : prev.map((j) => (j.id === id ? { ...j, ...change } : j)),
    );
    if (change === null) setTotal((t) => Math.max(0, t - 1));
  }, []);

  return { items, total, facets, loading, error, loadMore, reload, patch };
}
