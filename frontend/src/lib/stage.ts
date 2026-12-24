// Career-stage facts, derived by Go (ProfileService.DeriveStage →
// internal/profile/stage.go + facts.go) and cached here so the UI keeps its
// synchronous read API.
//
// Why the cache: the stage rules are parametric computations (they see the
// whole profile), so they cannot be generated constants — they live in Go and
// are fetched over the bridge. Every entry point that hands a profile to the
// UI warms the cache first (useProfile, ProfilePage's adopt and its debounced
// validation), so the reads below hit. A miss fires a refresh and returns the
// neutral "nothing narrowed" info until it lands.
import { createContext, useContext } from "react";
import { ProfileService } from "./api";
import type { profile } from "./api";
import { careerStages, prefEmploymentTypes, seniorityOrder, stageSeniorityDefaults, studentStages } from "./vocab.generated";

/** Career stages the profile can name explicitly (profile.CareerStages in Go, generated). */
export type Stage = (typeof careerStages)[number];

/** The derived stage facts of one profile (services.StageInfo). */
export interface StageInfo {
  stage: string;
  studentMode: boolean;
  wantedSeniority: string[];
}

/**
 * UI policy, unchanged from the old hand copy: a blank profile says nothing,
 * so nothing is narrowed for it. Go's profile.Stage derives "new_grad" for an
 * empty profile; the UI has always treated blank as "experienced" instead.
 * Explicit choices (careerStage, seniorityLevels) still win over the guard.
 */
function isBlankProfile(p: profile.Profile | null | undefined): boolean {
  return !p || (!(p.education?.length) && !(p.experience?.length) && !(p.projects?.length) && !(p.skills?.some((g) => g.items?.length)));
}

/** Seniority levels to preselect for a stage: profile.WantedSeniority's defaults, computed by Go at generation time (cmd/genvocab). */
export function defaultSeniority(stage: string): string[] {
  return [...(stageSeniorityDefaults[stage] ?? seniorityOrder)];
}

/** The seniority levels from one level up. */
export function levelsFrom(level: (typeof seniorityOrder)[number]): string[] {
  return seniorityOrder.slice(seniorityOrder.indexOf(level));
}

/** The employment types to offer: the student ones only to students, or while still chosen. */
export function offeredEmploymentTypes(student: boolean, chosen: readonly string[] | null | undefined) {
  return prefEmploymentTypes.filter((k) => student || (k !== "internship" && k !== "new_grad") || (chosen ?? []).includes(k));
}

/** The blank-profile guard above, as a StageInfo (explicit choices respected). */
function guardInfo(p: profile.Profile | null | undefined): StageInfo {
  const explicit = p?.preferences?.careerStage ?? "";
  const stage = explicit || "experienced";
  const levels = p?.preferences?.seniorityLevels;
  return {
    stage,
    studentMode: studentStages.includes(stage),
    wantedSeniority: levels?.length ? [...levels] : defaultSeniority(stage),
  };
}

// --- Synchronous cache over ProfileService.DeriveStage --------------------------

const cache = new Map<string, StageInfo>();
const inflight = new Map<string, Promise<StageInfo>>();
const MAX_ENTRIES = 64;

/** The rules only see calendar days and months, so the cache key quantizes `now` to the local day. */
function dayKey(d: Date): string {
  return `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
}

function keyOf(p: profile.Profile, now: Date): string {
  return `${dayKey(now)}|${JSON.stringify(p)}`;
}

function remember(key: string, info: StageInfo): void {
  if (cache.size >= MAX_ENTRIES) {
    const oldest = cache.keys().next().value;
    if (oldest !== undefined) cache.delete(oldest);
  }
  cache.set(key, info);
}

/** The Go timestamp layout (model.TimeFormat): UTC "2006-01-02T15:04:05Z". */
function goTime(d: Date): string {
  return d.toISOString().replace(/\.\d{3}Z$/, "Z");
}

/**
 * Fetches the stage facts of p from Go and caches them. Never rejects: on a
 * bridge error it returns the neutral guard info so callers keep rendering.
 * Concurrent callers for the same profile share one bridge call.
 */
export function deriveStageInfo(p: profile.Profile | null | undefined, now = new Date()): Promise<StageInfo> {
  if (!p || isBlankProfile(p)) return Promise.resolve(guardInfo(p));
  const key = keyOf(p, now);
  const hit = cache.get(key);
  if (hit) return Promise.resolve(hit);
  const flying = inflight.get(key);
  if (flying) return flying;
  const req = (async () => {
    try {
      const info = await ProfileService.DeriveStage(p, goTime(now));
      const normalized: StageInfo = { stage: info.stage, studentMode: info.studentMode, wantedSeniority: info.wantedSeniority ?? [] };
      remember(key, normalized);
      return normalized;
    } catch {
      return guardInfo(p);
    } finally {
      inflight.delete(key);
    }
  })();
  inflight.set(key, req);
  return req;
}

/** Synchronous read for render paths; the cache is warmed by deriveStageInfo at every entry point. */
function infoOf(p: profile.Profile | null | undefined, now: Date): StageInfo {
  if (!p || isBlankProfile(p)) return guardInfo(p);
  const hit = cache.get(keyOf(p, now));
  if (hit) return hit;
  void deriveStageInfo(p, now); // refresh so the next read hits
  return guardInfo(p); // neutral until the bridge answers
}

/** Student mode: Programs, class-year/GPA/graduation filters and internship fields only show then. */
export function isStudentMode(p: profile.Profile | null | undefined, now = new Date()): boolean {
  return infoOf(p, now).studentMode;
}

/** The seniority levels the user wants: explicit list, else the stage default (profile.WantedSeniority). */
export function wantedSeniority(p: profile.Profile | null | undefined, now = new Date()): string[] {
  return [...infoOf(p, now).wantedSeniority];
}

/** Stage facts of the profile draft open in the Profile screen (provided by ProfilePage). */
export const DraftStageContext = createContext<StageInfo | null>(null);

/** Hook for the Profile screen sections: the Go-derived facts of the draft being edited. */
export function useDraftStage(p: profile.Profile): StageInfo {
  return useContext(DraftStageContext) ?? infoOf(p, new Date());
}
