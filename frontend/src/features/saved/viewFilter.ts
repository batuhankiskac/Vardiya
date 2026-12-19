import { model } from "../../lib/api";

/** The inbox's default filter (what "no filters" means). */
export const defaultFilter = (): model.JobFilter => ({
  types: [],
  remote: [],
  cities: [],
  countries: [],
  companies: [],
  sources: [],
  states: [],
  roleCategories: [],
  seniority: [],
  homeCountry: "",
  query: "",
  hideClosed: true,
  sort: "newest",
  minScore: 0,
  hideFilteredOut: false,
  hideSuspicious: false,
  hideStale: true,
  levels: [],
  places: [],
  hideSenior: false,
});

/** Fills missing array fields (Go nil slices arrive as null) so the filter panel can read them. */
export function normalizeFilter(f: Partial<model.JobFilter> | null | undefined): model.JobFilter {
  const d = defaultFilter();
  return { ...d, ...(f ?? {}), ...nonNullArrays(f) } as model.JobFilter;
}

function nonNullArrays(f: Partial<model.JobFilter> | null | undefined): Partial<model.JobFilter> {
  const out: Record<string, unknown> = {};
  const d = defaultFilter() as unknown as Record<string, unknown>;
  for (const k of Object.keys(d)) {
    if (Array.isArray(d[k])) out[k] = ((f as Record<string, unknown> | null | undefined)?.[k] as unknown[] | null | undefined) ?? [];
  }
  return out as Partial<model.JobFilter>;
}

/** Stable comparison of two filters (key order and null/[] differences ignored). */
export function sameFilter(a: model.JobFilter, b: model.JobFilter): boolean {
  const norm = (f: model.JobFilter) => {
    const n = normalizeFilter(f) as unknown as Record<string, unknown>;
    return JSON.stringify(Object.keys(n).sort().map((k) => [k, n[k]]));
  };
  return norm(a) === norm(b);
}
