import { model } from "../../lib/api";
import { jobFilterFieldDefaults } from "../../lib/vocab.generated";

/**
 * UI policy defaults: what "no filters" means (closed/stale postings hidden,
 * newest first). The field set and the zero values come from Go —
 * jobFilterFieldDefaults is generated from model.JobFilter by cmd/genvocab, so
 * a new Go field fails tsc until the file is regenerated and normalizeFilter
 * (which iterates these keys) can never miss it.
 */
const uiPolicyDefaults = { hideClosed: true, hideStale: true, sort: "newest" } as const;

/** The inbox's default filter (what "no filters" means). */
export const defaultFilter = (): model.JobFilter => ({ ...jobFilterFieldDefaults(), ...uiPolicyDefaults });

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
    return JSON.stringify(Object.keys(n).sort().map((k) => [k, Array.isArray(n[k]) ? [...(n[k] as string[])].sort() : n[k]])); // lists are sets
  };
  return norm(a) === norm(b);
}
