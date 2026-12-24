import { useEffect, useState } from "react";
import { ProfileService, type profile } from "./api";
import { deriveStageInfo } from "./stage";
import { errText } from "./errors";
import { toast } from "./toast";
import { t } from "../i18n";

export interface ProfileState {
  /**
   * The loaded profile; null when none exists. A failed reload keeps the last
   * known profile, so the stage reads (Programs nav, inbox chips) never see an
   * error masquerade as a blank profile.
   */
  profile: profile.Profile | null;
  /** Set when the load failed; the profile is unknown then, not blank. */
  error: string;
}

/**
 * Loads the profile and reloads whenever `dep` changes (e.g. after the user
 * leaves the Profile screen).
 *
 * A load error is visible (toast) and distinct from a genuinely blank profile:
 * the last known profile keeps driving the synchronous stage reads instead of
 * null being derived as "experienced" and silently closing student mode.
 */
export function useProfile(dep: unknown = 0): ProfileState {
  const [state, setState] = useState<ProfileState>({ profile: null, error: "" });
  useEffect(() => {
    let live = true;
    ProfileService.Get()
      .then(async (d) => {
        const prof = d.exists ? (d.profile ?? null) : null;
        // Warm the Go stage cache before the profile reaches the UI, so the
        // synchronous stage reads (Programs nav, inbox chips) never see it cold.
        if (prof) await deriveStageInfo(prof);
        if (live) setState({ profile: prof, error: "" });
      })
      .catch((e) => {
        if (!live) return;
        const text = errText(e);
        setState((s) => ({ profile: s.profile, error: text }));
        toast(t("app.profileLoadError", { error: text }), "error");
      });
    return () => {
      live = false;
    };
  }, [dep]);
  return state;
}
