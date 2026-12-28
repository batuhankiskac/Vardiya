/**
 * Vardiya's tiny typed i18n layer (no external dependency).
 *
 * - `t("ns.area.item", { name })` looks the key up in the current locale's
 *   dictionary, falling back to Turkish, then to the key itself.
 * - `{name}` placeholders are replaced by the given values. A `count` value is
 *   number-formatted for the locale and, when the entry is a Plural object
 *   ({ one, other }), picks the form via Intl.PluralRules.
 * - The locale lives in module state; `useLocale()` / `useT()` subscribe a
 *   component so it re-renders on a switch. App calls `useLocale()` at the top,
 *   and nothing below it is memoised, so a switch re-renders the whole tree.
 *   Code outside React (toasts, label maps) just calls `t()` at use time.
 * - Persistence: localStorage ("vardiya.language") for the first paint and the
 *   settings table (key "ui.language", values "tr"/"en") as the source of
 *   truth that the Go side (tray, notifications) reads too.
 *
 * See docs/I18N.md for conventions.
 */
import { useSyncExternalStore } from "react";
import { AppService } from "../lib/api";
import { tr, type Dict } from "./tr";
import { en } from "./en";
import type { Leaves, Plural, Vars } from "./types";

export type { Plural, Vars, Messages } from "./types";
export type { Dict } from "./tr";

export type Locale = "tr" | "en";
export const locales: Locale[] = ["tr", "en"];
/** Language names are shown in their own language, never translated. */
export const localeNames: Record<Locale, string> = { tr: "Türkçe", en: "English" };

/** Every valid translation key ("settings.language.title"). */
export type MessageKey = Leaves<Dict>;

const dictionaries: Record<Locale, Dict> = { tr, en };

const STORAGE_KEY = "vardiya.language";
/** Settings-table key shared with Go (internal/i18n.SettingKey). */
export const SETTING_KEY = "ui.language";

let current: Locale = "tr";
let saved: Promise<void> = Promise.resolve();
const listeners = new Set<() => void>();

export function isLocale(v: unknown): v is Locale {
  return v === "tr" || v === "en";
}

export function getLocale(): Locale {
  return current;
}

/** BCP-47 tag used for Intl formatters. English uses en-GB (day-month order, 24h) to suit users in Turkey. */
export function intlLocale(l: Locale = current): string {
  return l === "tr" ? "tr-TR" : "en-GB";
}

/** The active dictionary (for label maps that expose whole sub-objects). */
export function dict(l: Locale = current): Dict {
  return dictionaries[l];
}

function apply(l: Locale) {
  if (l === current) return;
  current = l;
  document.documentElement.lang = l;
  for (const fn of listeners) fn();
}

/** Switch the UI language now and persist it (localStorage + settings table). */
export function setLocale(l: Locale): void {
  apply(l);
  try {
    localStorage.setItem(STORAGE_KEY, l);
  } catch {
    /* storage may be unavailable; the settings copy still works */
  }
  saved = AppService.SetUIState(SETTING_KEY, l).catch(() => {});
}

/**
 * Resolves once the last language switch is stored in the settings table.
 * Await it before re-fetching text that Go renders in the UI language.
 */
export function whenLocaleSaved(): Promise<void> {
  return saved;
}

/** Locale for a first launch: Turkish unless the OS/webview language is clearly not Turkish. */
export function detectLocale(langs: readonly string[] = typeof navigator !== "undefined" ? navigator.languages ?? [navigator.language] : []): Locale {
  const first = (langs[0] ?? "").toLowerCase();
  if (!first || first.startsWith("tr")) return "tr";
  return "en";
}

/**
 * Apply the cached locale synchronously (before the first render), then
 * reconcile with the stored setting. On a first launch (nothing stored) the
 * detected locale is written so Go uses the same language.
 */
export function initLocale(): void {
  let cached: string | null = null;
  try {
    cached = localStorage.getItem(STORAGE_KEY);
  } catch {
    /* ignore */
  }
  apply(isLocale(cached) ? cached : detectLocale());
  document.documentElement.lang = current;
  // Until the answer is here Go may still write in another language.
  saved = AppService.GetUIState(SETTING_KEY)
    .then((v) => {
      if (isLocale(v)) {
        apply(v);
        try {
          localStorage.setItem(STORAGE_KEY, v);
        } catch {
          /* ignore */
        }
      } else {
        setLocale(isLocale(cached) ? cached : detectLocale());
        return saved; // the one setLocale started
      }
    })
    .catch(() => {});
}

function subscribe(fn: () => void) {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

/** The current locale; re-renders the component when it changes. */
export function useLocale(): Locale {
  return useSyncExternalStore(subscribe, getLocale);
}

/** `t` for components: subscribes to locale changes, then returns the global `t`. */
export function useT(): typeof t {
  useLocale();
  return t;
}

function lookup(d: unknown, key: string): string | Plural | undefined {
  let cur: unknown = d;
  for (const part of key.split(".")) {
    if (cur === null || typeof cur !== "object" || !Object.prototype.hasOwnProperty.call(cur, part)) return undefined;
    cur = (cur as Record<string, unknown>)[part];
  }
  if (typeof cur === "string") return cur;
  if (cur && typeof cur === "object" && "other" in cur) return cur as Plural;
  return undefined;
}

const pluralRules = new Map<string, Intl.PluralRules>();
function pluralForm(n: number): "one" | "other" {
  const tag = intlLocale();
  let pr = pluralRules.get(tag);
  if (!pr) pluralRules.set(tag, (pr = new Intl.PluralRules(tag)));
  return pr.select(n) === "one" ? "one" : "other";
}

const countFmt = new Map<string, Intl.NumberFormat>();
function formatCount(n: number): string {
  const tag = intlLocale();
  let f = countFmt.get(tag);
  if (!f) countFmt.set(tag, (f = new Intl.NumberFormat(tag)));
  return f.format(n);
}

/** Replace `{name}` placeholders. Unknown placeholders are left as they are. */
export function interpolate(msg: string, vars?: Vars): string {
  if (!vars) return msg;
  return msg.replace(/\{(\w+)\}/g, (m, name: string) => {
    const v = vars[name];
    if (v === undefined) return m;
    if (name === "count" && typeof v === "number") return formatCount(v);
    return String(v);
  });
}

/** Resolve the raw entry for a key (current locale, then Turkish). */
function resolve(key: string): string | Plural | undefined {
  return lookup(dictionaries[current], key) ?? (current !== "tr" ? lookup(tr, key) : undefined);
}

/**
 * Translate a key. Plural entries need `vars.count`.
 * @example t("app.fetching", { done: 3, total: 10 })
 * @example t("common.jobs", { count: 2294 }) // "2.294 ilan" / "2,294 jobs"
 */
export function t(key: MessageKey, vars?: Vars): string {
  const n = typeof vars?.count === "number" ? vars.count : Number(vars?.count ?? 0);
  return interpolate(rawMessage(key, n), vars);
}

/** The uninterpolated message for a key (plural form chosen by `count`); the key itself when unknown. */
export function rawMessage(key: MessageKey, count = 0): string {
  const entry = resolve(key);
  if (entry === undefined) return key;
  if (typeof entry === "string") return entry;
  return entry[pluralForm(count)] ?? entry.other;
}

/** Like t() but for keys computed at run time; returns `fallback` (default: the key) when unknown. */
export function tDynamic(key: string, vars?: Vars, fallback?: string): string {
  return resolve(key) === undefined ? (fallback ?? key) : t(key as MessageKey, vars);
}

export * from "./format";
export { tRich } from "./rich";
