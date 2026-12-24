import { useEffect, useState } from "react";
import { ProfileService, type profile } from "./api";
import { deriveStageInfo } from "./stage";

/** Loads the profile and reloads whenever `dep` changes (e.g. after the user leaves the Profile screen). */
export function useProfile(dep: unknown = 0): profile.Profile | null {
  const [p, setP] = useState<profile.Profile | null>(null);
  useEffect(() => {
    let live = true;
    ProfileService.Get()
      .then(async (d) => {
        const prof = d.exists ? (d.profile ?? null) : null;
        // Warm the Go stage cache before the profile reaches the UI, so the
        // synchronous stage reads (Programs nav, inbox chips) never see it cold.
        if (prof) await deriveStageInfo(prof);
        if (live) setP(prof);
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [dep]);
  return p;
}
