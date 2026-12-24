// UI labels for enum values coming from Go, in the current UI language.
//
// The exported maps keep their old shape (Record<string, string>, indexable,
// Object.entries-able) but are live views over the active dictionary
// (i18n/<locale>/labels.ts): every read returns the current language's text.
// Components re-render on a language switch because App subscribes with
// useLocale(); code that caches a label (useMemo, state) must include the
// locale in its dependencies.
import { dict, fmtRegion, interpolate, type Dict } from "../i18n";
import { aggregatorSources, cefrLevels, declPrefix, seniorityOrder, userATS, type RoleCategory, type SeniorityLevel, type UserATS } from "./vocab.generated";

// Lists whose source of truth is Go are re-exported from the generated file
// (cmd/genvocab); they are not re-declared here. aggregatorSources feeds the
// "via <source>" attribution in JobDetail; seniorityOrder drives the seniority pickers.
export { aggregatorSources, seniorityOrder };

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

/** True for sources defined by a YAML file (ATS id "x-<id>", see docs/SOURCES.md); the prefix is model.DeclPrefix (generated). */
export const isCustomSource = (ats: string) => ats.startsWith(declPrefix);

/** What the per-source "queries" list means for a source (hidden when absent). */
export const queryLabels: Record<string, { title: string; hint: string }> = localized((l) => l.query);

/** Per-value UI text of the "add company" dialog. Membership and order come from services.userATS (generated); this Record is the compile-time guard — a Go whitelist change fails tsc here until the text is added. `hint` stays a getter so it follows the UI language. */
const addableATSMeta: Record<UserATS, { label: string; hint: string }> = {
  greenhouse: { label: "Greenhouse", get hint() { return dict().labels.atsHint.greenhouse; } },
  lever: { label: "Lever", hint: "jobs.lever.co/<slug>" },
  ashby: { label: "Ashby", hint: "jobs.ashbyhq.com/<slug>" },
  workable: { label: "Workable", hint: "apply.workable.com/<slug>" },
  smartrecruiters: { label: "SmartRecruiters", get hint() { return dict().labels.atsHint.smartrecruiters; } },
  recruitee: { label: "Recruitee", hint: "<slug>.recruitee.com" },
};

/** ATS types the "add company" dialog accepts, in services.userATS order (generated). */
export const addableATS: { value: string; label: string; hint: string }[] = userATS.map((value) => {
  const meta = addableATSMeta[value];
  return {
    value,
    get label() {
      return meta.label;
    },
    get hint() {
      return meta.hint;
    },
  };
});

export const roleLabels: Record<string, string> = localized((l) => l.role);

type RoleGroupId = keyof Labels["roleGroup"];
// The grouping itself is UI policy (Go has no group concept); the member values
// are checked against roles.All (generated) at compile time — see labelKeyCoverage.
const roleGroupDefs = [
  { id: "tech", roles: ["software", "data", "devops-cloud", "security", "hardware-embedded", "product-design"] },
  { id: "healthEdu", roles: ["healthcare", "education"] },
  { id: "businessFinance", roles: ["finance-accounting", "sales-marketing", "hr-admin", "customer-service", "legal"] },
  { id: "fieldService", roles: ["operations-logistics", "manufacturing-trades", "hospitality-retail"] },
  { id: "otherFields", roles: ["engineering", "media-creative", "public-social", "other"] },
] as const satisfies readonly { id: RoleGroupId; roles: readonly string[] }[];

type GroupedRole = (typeof roleGroupDefs)[number]["roles"][number];

/** Role groups for pickers (onboarding, profile, filters). Member values mirror roles.All in Go (generated); `business` is legacy and omitted. `title` follows the UI language. */
export const roleGroups: { id: string; title: string; roles: string[] }[] = roleGroupDefs.map((g) => ({
  id: g.id,
  roles: [...g.roles],
  get title() {
    return dict().labels.roleGroup[g.id];
  },
}));

/**
 * Compile-time guards: a Go vocabulary change fails tsc here instead of silently
 * drifting — every Go seniority/role value needs a dictionary key, and every
 * roles.All value must stay grouped (and no unknown value may be grouped).
 */
export const labelKeyCoverage: {
  seniority: Exclude<SeniorityLevel, keyof Dict["labels"]["seniority"]> extends never ? true : never;
  roles: Exclude<RoleCategory, keyof Dict["labels"]["role"]> extends never ? true : never;
  ungroupedRoles: Exclude<RoleCategory, GroupedRole> extends never ? true : never;
  unknownGroupedRoles: Exclude<GroupedRole, RoleCategory> extends never ? true : never;
} = { seniority: true, roles: true, ungroupedRoles: true, unknownGroupedRoles: true };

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

/** Hard-filter names (internal/match/filters.go). */
export const filterLabels: Record<string, string> = localized((l) => l.filter);
export const rubricStatusLabels: Record<string, string> = localized((l) => l.rubricStatus);
export const rubricWeightLabels: Record<string, string> = localized((l) => l.rubricWeight);
export const skillLevelLabels: Record<string, string> = localized((l) => l.skillLevel);

/** CEFR levels a profile language may name (profile validate.go cefr whitelist, generated); "" = unspecified, a UI-only option. */
export const langLevelOptions: string[] = ["", ...cefrLevels];

export const experienceTypeLabels: Record<string, string> = localized((l) => l.experienceType);
