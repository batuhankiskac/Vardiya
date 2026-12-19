import type { profile } from "./api";

/** Career stages the profile can name explicitly (mirrors profile.Preferences.CareerStage). */
export type Stage = "student" | "new_grad" | "experienced" | "career_change";

function currentYM(now: Date): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

/** Stage from the profile: the explicit choice, else derived (education still running => student, else experienced). */
export function stageOf(p: profile.Profile | null | undefined, now = new Date()): Stage {
  const s = p?.preferences?.careerStage as Stage | "" | undefined;
  if (s) return s;
  const ym = currentYM(now);
  const studying = (p?.education ?? []).some((e) => !e.end || e.end >= ym);
  return studying ? "student" : "experienced";
}

/** Student mode: Programs, class-year/GPA/graduation filters and internship fields only show then. */
export function isStudentMode(p: profile.Profile | null | undefined, now = new Date()): boolean {
  const s = p?.preferences?.careerStage;
  if (s) return s === "student" || s === "new_grad";
  const ym = currentYM(now);
  return (p?.education ?? []).some((e) => !e.end || e.end >= ym);
}

/** Seniority levels to preselect for a stage (matches profile.WantedSeniority defaults). */
export function defaultSeniority(stage: Stage): string[] {
  switch (stage) {
    case "student":
    case "new_grad":
      return ["intern", "junior"];
    case "career_change":
      return ["intern", "junior", "mid"];
    default:
      return ["intern", "junior", "mid", "senior", "lead", "manager", "director"];
  }
}

/** The seniority levels the user wants: explicit list, else the stage default. */
export function wantedSeniority(p: profile.Profile | null | undefined, now = new Date()): string[] {
  const l = p?.preferences?.seniorityLevels;
  if (l && l.length) return l;
  return defaultSeniority(stageOf(p, now));
}
