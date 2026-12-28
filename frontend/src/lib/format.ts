// Date/time helpers for job lists and details, in the current UI language.
import { fmtDate, fmtDecimal, fmtRelative, t } from "../i18n";
import { endOfDaySuffix } from "./vocab.generated";

/**
 * True for the stored form of a deadline that names only a date (model.EndOfDay:
 * 23:59:59 Turkish time). The suffix is generated from Go by cmd/genvocab, so the
 * two sides cannot drift apart.
 */
export function isEndOfDayIso(iso: string): boolean {
  return iso.endsWith(endOfDaySuffix);
}

function parse(iso: string): Date | null {
  if (!iso) return null;
  // A bare date is that day here; Date would read it as midnight UTC.
  const d = new Date(/^\d{4}-\d{2}-\d{2}$/.test(iso) ? `${iso}T00:00:00` : iso);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** Calendar days from now to d: "dün" and "evvelsi gün" name days, not periods of 24 hours. */
function calendarDays(d: Date, now: Date): number {
  const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  return Math.round((day(d) - day(now)) / 86400000);
}

/** "3 gün önce" / "3 days ago", "dün" / "yesterday"; "" for empty input. */
export function relativeTime(iso: string, now = Date.now()): string {
  const d = parse(iso);
  if (!d) return "";
  const sec = Math.round((d.getTime() - now) / 1000);
  const abs = Math.abs(sec);
  if (abs < 60) return t("common.time.justNow");
  if (abs < 3600) return fmtRelative(Math.round(sec / 60), "minute");
  if (abs < 86400) return fmtRelative(Math.round(sec / 3600), "hour");
  if (abs < 86400 * 30) return fmtRelative(calendarDays(d, new Date(now)), "day");
  if (abs < 86400 * 365) return fmtRelative(Math.round(sec / (86400 * 30)), "month");
  return fmtRelative(Math.round(sec / (86400 * 365)), "year");
}

/** "12 Ara 2026" / "12 Dec 2026". */
export function formatDate(iso: string): string {
  const d = parse(iso);
  return d ? fmtDate(d) : "";
}

/**
 * The day of a deadline. A deadline that names only a date is stored as
 * 23:59:59 Turkish time (model.EndOfDay); it is that day in every time zone.
 */
export function formatDeadlineDate(iso: string): string {
  return formatDate(isEndOfDayIso(iso) ? iso.slice(0, 10) : iso);
}

/**
 * The time of publication for the functions here. A board that gives only the day is
 * stored as 00:00 UTC; it is that day in every time zone.
 */
export function postedIso(iso: string): string {
  return iso.replace(/T00:00:00(\.0+)?(Z|\+00:00)$/, "");
}

/** "12 Ara 14:05" / "12 Dec, 14:05". */
export function formatDateTime(iso: string): string {
  const d = parse(iso);
  return d ? fmtDate(d, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }) : "";
}

/** Short duration for fetch timings: "850 ms", "3,2 sn" / "3.2 s". */
export function formatDuration(ms: number): string {
  if (!ms) return "";
  if (ms < 1000) return `${ms} ms`;
  return t("common.time.seconds", { n: fmtDecimal(ms / 1000) });
}

/** Compact age for dense list columns: "şimdi", "12 dk", "5 sa", "3 gün" / "now", "12 min", "5 h", "3 d". */
export function shortAge(iso: string, now = Date.now()): string {
  const d = parse(iso);
  if (!d) return "";
  const sec = Math.max(0, Math.round((now - d.getTime()) / 1000));
  if (sec < 60) return t("common.age.now");
  if (sec < 3600) return t("common.age.minutes", { n: Math.round(sec / 60) });
  if (sec < 86400) return t("common.age.hours", { n: Math.round(sec / 3600) });
  if (sec < 86400 * 30) return t("common.age.days", { n: Math.round(sec / 86400) });
  if (sec < 86400 * 365) return t("common.age.months", { n: Math.round(sec / (86400 * 30)) });
  return t("common.age.years", { n: Math.round(sec / (86400 * 365)) });
}

/** Full date and 24h time for tooltips. */
export function fullDateTime(iso: string): string {
  const d = parse(iso);
  if (d && /^\d{4}-\d{2}-\d{2}$/.test(iso)) return fmtDate(d);
  return d ? `${fmtDate(d)} ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}` : "";
}
