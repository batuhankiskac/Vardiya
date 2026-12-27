import { useState } from "react";

const FILTERS_KEY = "vardiya.inbox-filters";

/** Whether the filter column is shown; remembered across launches. */
export function useFiltersOpen() {
  // The facet column can fold away so the detail sheet keeps its width on small windows.
  const [filtersOpen, setFiltersOpen] = useState(() => {
    try {
      const v = localStorage.getItem(FILTERS_KEY);
      // No stored choice yet: open on roomy windows, folded on small ones.
      return v === null ? window.innerWidth >= 1280 : v !== "0";
    } catch {
      return window.innerWidth >= 1280;
    }
  });
  const toggleFilters = () =>
    setFiltersOpen((o) => {
      try {
        localStorage.setItem(FILTERS_KEY, o ? "0" : "1");
      } catch {
        /* storage may be unavailable */
      }
      return !o;
    });
  return [filtersOpen, toggleFilters] as const;
}
