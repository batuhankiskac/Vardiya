// UI labels for enum values coming from Go, in the current UI language.
//
// The exported maps keep their old shape (Record<string, string>, indexable,
// Object.entries-able) but are live views over the active dictionary
// (i18n/<locale>/labels.ts): every read returns the current language's text.
// Components re-render on a language switch because App subscribes with
// useLocale(); code that caches a label (useMemo, state) must include the
// locale in its dependencies.
import { dict, fmtRegion, interpolate, type Dict } from "../i18n";

type Labels = Dict["labels"];

/** A read-only Record view over `pick(currentDictionary)`. */
function localized<T extends object>(pick: (l: Labels) => T): T {
  const cur = () => pick(dict().labels) as Record<string, unknown>;
  const own = (o: object, k: PropertyKey) => typeof k === "string" && Object.prototype.hasOwnProperty.call(o, k);
  return new Proxy({} as T, {
    get: (_, k) => {
      const o = cur();
      return own(o, k) ? o[k as string] : undefined;
    },
    has: (_, k) => own(cur(), k),
    ownKeys: () => Object.keys(cur()),
    getOwnPropertyDescriptor: (_, k) => {
      const o = cur();
      return own(o, k) ? { value: o[k as string], enumerable: true, configurable: true, writable: false } : undefined;
    },
    set: () => false,
  });
}

export const typeLabels: Record<string, string> = localized((l) => l.type);
export const remoteLabels: Record<string, string> = localized((l) => l.remote);
export const sourceLabels: Record<string, string> = localized((l) => l.source);

/** Sources that are feeds of other employers' jobs: the UI says "via <source>" and links back (their terms ask for attribution). */
export const aggregatorSources = ["remotive", "remoteok", "arbeitnow", "himalayas", "weworkremotely", "hackernews"];

/** True for sources defined by a YAML file (ATS id "x-<id>", see docs/SOURCES.md). */
export const isCustomSource = (ats: string) => ats.startsWith("x-");

/** What the per-source "queries" list means for a source (hidden when absent). */
export const queryLabels: Record<string, { title: string; hint: string }> = localized((l) => l.query);

/** ATS types the "add company" dialog accepts. `hint` is a getter so it follows the UI language. */
export const addableATS: { value: string; label: string; hint: string }[] = [
  { value: "greenhouse", label: "Greenhouse", get hint() { return dict().labels.atsHint.greenhouse; } },
  { value: "lever", label: "Lever", hint: "jobs.lever.co/<slug>" },
  { value: "ashby", label: "Ashby", hint: "jobs.ashbyhq.com/<slug>" },
  { value: "workable", label: "Workable", hint: "apply.workable.com/<slug>" },
  { value: "smartrecruiters", label: "SmartRecruiters", get hint() { return dict().labels.atsHint.smartrecruiters; } },
  { value: "recruitee", label: "Recruitee", hint: "<slug>.recruitee.com" },
];

export const roleLabels: Record<string, string> = localized((l) => l.role);

type RoleGroupId = keyof Labels["roleGroup"];
const roleGroupDefs: { id: RoleGroupId; roles: string[] }[] = [
  { id: "tech", roles: ["software", "data", "devops-cloud", "security", "hardware-embedded", "product-design"] },
  { id: "healthEdu", roles: ["healthcare", "education"] },
  { id: "businessFinance", roles: ["finance-accounting", "sales-marketing", "hr-admin", "customer-service", "legal"] },
  { id: "fieldService", roles: ["operations-logistics", "manufacturing-trades", "hospitality-retail"] },
  { id: "otherFields", roles: ["engineering", "media-creative", "public-social", "other"] },
];

/** Role groups for pickers (onboarding, profile, filters). Mirrors roles.All in Go; `business` is legacy and omitted. `title` follows the UI language. */
export const roleGroups: { id: string; title: string; roles: string[] }[] = roleGroupDefs.map((g) => ({
  id: g.id,
  roles: g.roles,
  get title() {
    return dict().labels.roleGroup[g.id];
  },
}));

/** Flat list in group order: the single source for every role picker. */
export const roleOrder: string[] = roleGroupDefs.flatMap((g) => g.roles);

/** Seniority levels in ascending order (mirrors profile.SeniorityLevels). */
export const seniorityOrder = ["intern", "junior", "mid", "senior", "lead", "manager", "director"];

export const seniorityLabels: Record<string, string> = localized((l) => l.seniority);
export const careerStageLabels: Record<string, string> = localized((l) => l.careerStage);
export const careerStageHints: Record<string, string> = localized((l) => l.careerStageHint);
export const extractionLabels: Record<string, string> = localized((l) => l.extraction);
export const evidenceFieldLabels: Record<string, string> = localized((l) => l.evidenceField);
export const stateLabels: Record<string, string> = localized((l) => l.state);

/** ISO-2 code -> country name in the UI language ("TR" -> "Türkiye" / "Turkey"). */
export function countryLabel(code: string): string {
  return fmtRegion(code);
}

/** Label of `value` in `map`, falling back to the raw value. Unknown "email:<x>" sources read "<x> (e-posta)". */
export function label(map: Record<string, string>, value: string): string {
  if (map === sourceLabels && value.startsWith("email:") && !(value in map)) return interpolate(dict().labels.emailSource, { name: value.slice(6) });
  // Declarative sources have no static label: show their id without the "x-" prefix.
  if (map === sourceLabels && !(value in map) && isCustomSource(value)) return value.slice(2);
  return map[value] ?? value;
}

export const matchStatusLabels: Record<string, string> = localized((l) => l.matchStatus);

/** Hard-filter names (internal/match/filters.go). */
export const filterLabels: Record<string, string> = localized((l) => l.filter);
export const rubricStatusLabels: Record<string, string> = localized((l) => l.rubricStatus);
export const rubricWeightLabels: Record<string, string> = localized((l) => l.rubricWeight);
export const skillLevelLabels: Record<string, string> = localized((l) => l.skillLevel);

export const langLevelOptions = ["", "A1", "A2", "B1", "B2", "C1", "C2", "native"];

export const experienceTypeLabels: Record<string, string> = localized((l) => l.experienceType);

/** Color tone of a 0-100 fit score. */
export function scoreTone(score: number): "success" | "accent" | "warning" | "neutral" {
  if (score >= 75) return "success";
  if (score >= 60) return "accent";
  if (score >= 40) return "warning";
  return "neutral";
}
