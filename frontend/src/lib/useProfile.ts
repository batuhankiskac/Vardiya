import { useEffect, useState } from "react";
import { ProfileService, type profile } from "./api";

/** Loads the profile and reloads whenever `dep` changes (e.g. after the user leaves the Profile screen). */
export function useProfile(dep: unknown = 0): profile.Profile | null {
  const [p, setP] = useState<profile.Profile | null>(null);
  useEffect(() => {
    let live = true;
    ProfileService.Get()
      .then((d) => live && setP(d.exists ? (d.profile ?? null) : null))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [dep]);
  return p;
}
