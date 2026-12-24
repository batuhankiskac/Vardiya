import type { profile } from "./api";

/** Career stages the profile can name explicitly (mirrors profile.Preferences.CareerStage). */
export type Stage = "student" | "new_grad" | "experienced" | "career_change";

/** Mirrors profile.StudyEnd: a month counts to its last day, a bare year ends with the summer. */
function studyEnd(s: string): number | null {
  const m = /^(\d{4})(?:-(\d{2})(?:-(\d{2}))?)?$/.exec(s);
  if (!m) return null;
  const year = Number(m[1]);
  if (!m[2]) return Date.UTC(year, 8, 1);
  return m[3] ? Date.UTC(year, Number(m[2]) - 1, Number(m[3])) : Date.UTC(year, Number(m[2]), 1);
}

/** Mirrors profile.studying: an entry without an end counts only when it has a start or a class year. */
function studying(e: profile.Education, now: Date): boolean {
  if (!e.end) return !!e.start || (e.classYear ?? 0) > 0;
  const end = studyEnd(e.end);
  return end !== null && end >= now.getTime() - 86400000;
}

/** Mirrors profile.workMonths: freelance, seasonal and untyped jobs added up, a month once and only when it is over. */
function workMonths(exp: profile.Experience[], now: Date): number {
  const month = (s: string) => {
    const m = /^(\d{4})(?:-(\d{2})(?:-\d{2})?)?$/.exec(s);
    return m ? Number(m[1]) * 12 + Number(m[2] ?? 1) - 1 : null;
  };
  const today = now.getFullYear() * 12 + now.getMonth();
  const worked = new Set<number>();
  for (const x of exp) {
    const start = month(x.start ?? "");
    const end = x.end ? month(x.end) : today;
    if (!x.company || !["", "freelance", "seasonal"].includes(x.type ?? "") || start === null || end === null) continue;
    for (let m = start; m < Math.min(end, today); m++) worked.add(m);
  }
  return worked.size;
}

/**
 * Stage from the profile, as profile.Stage in Go derives it: the explicit
 * choice, else education still running => student, else paid work or two years of other work => experienced,
 * else new_grad. An empty profile says nothing, so nothing is narrowed for it.
 */
export function stageOf(p: profile.Profile | null | undefined, now = new Date()): Stage {
  const s = p?.preferences?.careerStage as Stage | "" | undefined;
  if (s) return s;
  const edu = p?.education ?? [];
  const exp = p?.experience ?? [];
  if (!edu.length && !exp.length && !p?.projects?.length && !p?.skills?.some((g) => g.items?.length)) return "experienced";
  if (edu.some((e) => studying(e, now))) return "student";
  if (exp.some((x) => !!x.company && ["full_time", "part_time", "self_employed"].includes(x.type ?? ""))) return "experienced";
  return workMonths(exp, now) >= 24 ? "experienced" : "new_grad";
}

/** Student mode: Programs, class-year/GPA/graduation filters and internship fields only show then. */
export function isStudentMode(p: profile.Profile | null | undefined, now = new Date()): boolean {
  const s = stageOf(p, now);
  return s === "student" || s === "new_grad";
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
