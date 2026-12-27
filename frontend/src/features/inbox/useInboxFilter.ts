import { useCallback, useEffect, useRef, useState, type Dispatch, type MutableRefObject, type SetStateAction } from "react";
import { model, type profile } from "../../lib/api";
import { useCommand } from "../../lib/commands";
import { defaultFilter, normalizeFilter, sameFilter } from "../saved/viewFilter";
import { FIT_KEY, fitFields, fitKeys, readFitPref } from "./fitPreset";

interface Args {
  userProfile: profile.Profile | null;
  viewRequest: { filter: model.JobFilter; id: number | null } | null;
  activeView: model.SavedSearch | null;
  focusJob: { id: number; title: string; userState: model.UserState } | null;
  setSelectedId: Dispatch<SetStateAction<number | null>>;
  /** Shared with useInboxSelection, which keeps the jumped-to job open. */
  jumped: MutableRefObject<number | null>;
  jumping: MutableRefObject<boolean>;
}

/** The list filter: the "Fits me" preset, saved views, jumps to one job and the search text. */
export function useInboxFilter({ userProfile, viewRequest, activeView, focusJob, setSelectedId, jumped, jumping }: Args) {
  const [fit, setFit] = useState(readFitPref);
  const fitRef = useRef(fit);
  fitRef.current = fit;
  const prefsRef = useRef<profile.Profile | null>(null);
  // Until the profile is read the preset only hides senior postings; the rest is applied once it loads.
  const [filter, setFilter] = useState<model.JobFilter>(() => (readFitPref() ? ({ ...defaultFilter(), hideSenior: true } as model.JobFilter) : defaultFilter()));
  // What "no filters" means right now: the fit preset when "Bana uygun" is on.
  const baseline = useCallback((): model.JobFilter => (fitRef.current ? ({ ...defaultFilter(), ...fitFields(prefsRef.current) } as model.JobFilter) : defaultFilter()), []);
  const [query, setQuery] = useState("");
  // The filter a jump to one job replaced; back in place when the user searches or resets.
  const [beforeJump, setBeforeJump] = useState<model.JobFilter | null>(null);

  // The profile prop drives the fit preset: App's useProfile warms the Go stage
  // cache before the profile arrives, so baseline() reads wantedSeniority warm.
  // Onboarding and the profile screen change the profile while the inbox stays
  // mounted; while the filter still is the untouched startup/preset one, it
  // follows the new prefs.
  useEffect(() => {
    if (!userProfile) return;
    const old = baseline();
    prefsRef.current = userProfile;
    if (!fitRef.current) return;
    const next = baseline();
    const startup = { ...defaultFilter(), hideSenior: true } as model.JobFilter;
    const follow = (f: model.JobFilter) => (sameFilter(f, old) || sameFilter(f, startup) ? next : f);
    setFilter(follow);
    setBeforeJump((b) => b && follow(b));
  }, [userProfile, baseline]);

  const setFitMode = (on: boolean) => {
    try {
      localStorage.setItem(FIT_KEY, on ? "1" : "0");
    } catch {
      /* storage may be unavailable */
    }
    fitRef.current = on;
    setFit(on);
    if (beforeJump) setQuery(beforeJump.query);
    setBeforeJump(null);
    setFilter((f) => {
      const next = { ...(beforeJump ?? f) } as Record<string, unknown>;
      const src = (on ? baseline() : defaultFilter()) as unknown as Record<string, unknown>;
      for (const k of fitKeys) next[k] = src[k];
      return next as unknown as model.JobFilter;
    });
  };

  // Changing a filter after a jump keeps the jump's wide filter: it is no longer the preset.
  const keepJump = () => {
    if (!beforeJump) return;
    setBeforeJump(null);
    fitRef.current = false;
    setFit(false);
  };

  const search = (q: string) => {
    if (beforeJump) setFilter({ ...beforeJump, query: q } as model.JobFilter);
    setBeforeJump(null);
    setQuery(q);
  };

  const toggleIn = (key: "levels" | "places", value: string) => {
    keepJump();
    const fits = fitRef.current;
    setFilter((f) => {
      const cur = (f[key] ?? []) as string[];
      let next = cur.includes(value) ? cur.filter((v) => v !== value) : [...cur, value];
      if (key === "places" && (fits || cur.includes("unknown"))) {
        // "unknown" has no chip: it comes and goes with the cities. Left alone it
        // would show nothing but the postings without a city.
        const cities = next.filter((v) => v !== "unknown" && v !== "remote");
        next = [...cities, ...(cities.length ? ["unknown"] : []), ...next.filter((v) => v === "remote")];
      }
      return { ...f, [key]: next } as model.JobFilter;
    });
  };

  // Open a saved view (or reset to the default filter).
  useEffect(() => {
    if (!viewRequest) return;
    let f = normalizeFilter(viewRequest.filter);
    // "Gelen Kutusu" itself (no saved view) opens in the remembered mode.
    const on = viewRequest.id === null && sameFilter(f, defaultFilter()) && readFitPref();
    fitRef.current = on;
    setFit(on);
    if (on) f = baseline();
    setBeforeJump(null);
    setQuery(f.query);
    setFilter(f);
  }, [viewRequest, baseline]);

  const current = useRef(filter);
  current.current = filter;
  // Narrow the list to one job so that it is loaded, and select it.
  const showJob = useCallback((id: number, title: string) => {
    jumped.current = id;
    jumping.current = true;
    // Override every filter that could hide the job: closed, stale, hidden, any user
    // state and suspicious-flagged postings. Callers (Insights, Today, palette)
    // may not know the job's current state, so all states are listed explicitly.
    const f = {
      ...defaultFilter(),
      hideClosed: false,
      hideSuspicious: false,
      hideStale: false,
      query: title,
      states: Object.values(model.UserState).filter((v) => v !== ""),
    };
    setBeforeJump((b) => b ?? current.current);
    setQuery(title);
    setFilter(f as model.JobFilter);
    setSelectedId(id);
  }, []);

  // Jump to a job picked in the palette.
  const hadView = useRef(false);
  useEffect(() => {
    if (!focusJob) return;
    showJob(focusJob.id, focusJob.title);
    if (!hadView.current) return;
    // The jump closed a saved view: the way back leads to the plain inbox.
    const on = readFitPref();
    fitRef.current = on;
    setFit(on);
    setBeforeJump(on ? baseline() : defaultFilter());
  }, [focusJob, showJob, baseline]);
  useEffect(() => {
    hadView.current = activeView !== null;
  }, [activeView]);
  // "Inbox" in the navigation ends the jump.
  const restore = useRef(() => {});
  restore.current = () => {
    if (!beforeJump) return;
    setQuery(beforeJump.query);
    setFilter(beforeJump);
    setBeforeJump(null);
  };
  useCommand("inbox-home", () => restore.current());

  // Debounce free text into the filter.
  useEffect(() => {
    const t = setTimeout(() => setFilter((f) => (f.query === query ? f : ({ ...f, query } as model.JobFilter))), 180);
    return () => clearTimeout(t);
  }, [query]);

  return { fit, filter, setFilter, query, beforeJump, setBeforeJump, setQuery, baseline, setFitMode, keepJump, search, toggleIn, showJob };
}
