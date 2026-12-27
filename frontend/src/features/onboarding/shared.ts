import type { profile } from "../../lib/api";

/** Jobs the first run sends to the provider (services.DefaultFirstJobsTopN). */
export const FIRST_TOP_N = 10;

/** What the preferences step edits; the home country is part of the basics. */
export type PrefsDraft = Partial<profile.Preferences> & { country?: string };

/** A step can veto/await "Devam" (e.g. save its form first); false keeps the step. */
export type BeforeNext = () => Promise<boolean>;
