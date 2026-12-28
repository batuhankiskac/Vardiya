import { model, type profile } from "../../lib/api";
import { isStudentMode, levelsFrom, wantedSeniority } from "../../lib/stage";
import { seniorityLabels } from "../../lib/labels";
import { employmentTypes, roleCategories } from "../../lib/vocab.generated";
import { t as translate } from "../../i18n";

export const FIT_KEY = "vardiya.inbox-fit";

/** The remembered "Fits me" choice; on unless the user switched to "All". */
export function readFitPref(): boolean {
  try {
    return localStorage.getItem(FIT_KEY) !== "0";
  } catch {
    return true;
  }
}

// A value written into profile.yaml by hand that the app does not know narrows nothing.
const known = (chosen: string[] | null | undefined, all: readonly string[]) => (chosen?.every((v) => all.includes(v)) ? chosen : []);

/**
 * The "Fits me" preset: the profile's preferences mapped approximately onto the
 * existing filter fields ("unknown never excludes": unknown type, role and city
 * stay in). This is NOT a mirror of internal/match's hard filters — e.g. with
 * wanted=[mid] the preset only sets hideSenior, so the store filter still lists
 * intern/junior postings that match's checkSeniority would fail. Without a
 * profile only senior postings are dropped.
 */
export function fitFields(p: profile.Profile | null): Partial<model.JobFilter> {
  const prefs = p?.preferences;
  const types = known(prefs?.employmentTypes, employmentTypes);
  const roles = known(prefs?.roleCategories, [...roleCategories, "business"]);
  // No city means every place, so remote work alone is no restriction.
  const cities = prefs?.cities ?? [];
  const places = cities.length ? [...cities, "unknown", ...(prefs?.remoteOk ? ["remote"] : [])] : [];
  // Senior postings are hidden only when the user does not want senior-or-above levels.
  const wantsSenior = wantedSeniority(p).some((l) => levelsFrom("senior").includes(l));
  return {
    types: types.length ? ([...types, "unknown"] as model.EmploymentType[]) : [],
    roleCategories: roles.length ? [...roles, "other", ""] : [],
    places,
    hideSenior: p ? !wantsSenior : true,
  };
}

export const fitKeys = ["types", "roleCategories", "places", "hideSenior"] as const;

/**
 * Quick seniority chips derived from the profile's wanted seniority, expressed
 * through the store filter's level values — an approximation of the wanted list,
 * not internal/match's hard filters. Internship / New grad (employment type)
 * appear only in student mode; "junior" also matches interns in the store
 * filter. Mid and above use their seniority slug (store support: see report).
 */
export function levelChipsFor(p: profile.Profile | null): { value: string; label: string }[] {
  const t = translate;
  const wanted = wantedSeniority(p);
  const chips: { value: string; label: string }[] = [];
  if (isStudentMode(p)) {
    chips.push({ value: "internship", label: t("inbox.page.chipInternship") }, { value: "new_grad", label: t("inbox.page.chipNewGrad") });
  }
  if (wanted.includes("junior") || wanted.includes("intern")) chips.push({ value: "junior", label: t("inbox.page.chipEntry") });
  for (const l of levelsFrom("mid")) {
    if (wanted.includes(l)) chips.push({ value: l, label: seniorityLabels[l] });
  }
  return chips;
}

/** Quick location chips: the profile's cities plus "Remote" when remote work is fine. */
export function placeChipsFor(p: profile.Profile | null): { value: string; label: string }[] {
  const chips = (p?.preferences?.cities ?? []).slice(0, 4).map((c) => ({ value: c, label: c }));
  if (p?.preferences?.remoteOk || chips.length === 0) chips.push({ value: "remote", label: translate("inbox.page.chipRemote") });
  return chips;
}
