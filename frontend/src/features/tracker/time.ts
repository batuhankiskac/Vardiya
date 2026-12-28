import { endOfDaySuffix } from "../../lib/vocab.generated";
// Helpers between Go's UTC "…Z" timestamps and local "YYYY-MM-DDTHH:mm" values (see DateFields.tsx).
import { fmtDate, t } from "../../i18n";
import { isEndOfDayIso } from "../../lib/format";

const pad = (n: number) => String(n).padStart(2, "0");

/** ISO (UTC) -> "YYYY-MM-DDTHH:mm" in local time; "" for empty/invalid. */
export function toLocalInput(iso: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** Local datetime-local value -> Go TimeFormat (UTC, no millis); "" stays "". */
export function fromLocalInput(v: string): string {
  if (!v) return "";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return "";
  return d.toISOString().replace(/\.\d{3}Z$/, "Z");
}

/**
 * The moment of a deadline or next step. A deadline that names only a date is
 * stored as 23:59:59 Turkish time (model.DeadlineIn); it ends with that day
 * here, not a day later east of Turkey or in the afternoon west of it.
 */
function at(iso: string): Date {
  return new Date(isEndOfDayIso(iso) ? `${iso.slice(0, 10)}T23:59:59` : iso);
}

/** Whole local calendar days from today to iso (negative = past). */
export function dayDiff(iso: string, now = new Date()): number {
  const d = at(iso);
  const a = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const b = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  return Math.round((b - a) / 86400000);
}

/** "Bugün 14:00" / "Today 14:00", "Yarın", "12 Oca 14:00" / "12 Jan 14:00". */
export function whenLabel(iso: string): string {
  if (!iso) return "";
  const d = at(iso);
  const diff = dayDiff(iso);
  const hasTime = d.getHours() !== 0 || d.getMinutes() !== 0;
  const time = hasTime ? ` ${pad(d.getHours())}:${pad(d.getMinutes())}` : "";
  if (diff === 0) return `${t("tracker.when.today")}${time}`;
  if (diff === 1) return `${t("tracker.when.tomorrow")}${time}`;
  if (diff === -1) return `${t("tracker.when.yesterday")}${time}`;
  // "3 Jan" reads as the nearest one: a day far from it names its year.
  const far = Math.abs(diff) > 180 || (Math.abs(diff) > 60 && d.getFullYear() !== new Date().getFullYear());
  const date = fmtDate(d, { day: "numeric", month: "short", ...(far ? { year: "numeric" as const } : {}) });
  return `${date}${time}`;
}

export function isOverdue(iso: string): boolean {
  return !!iso && dayDiff(iso) < 0;
}

/** A deadline for the picker; one without a time stands at 00:00. */
export function deadlineToInput(iso: string): string {
  return isEndOfDayIso(iso) ? `${iso.slice(0, 10)}T00:00` : toLocalInput(iso);
}

/** Left at 00:00, a deadline has no time: it is that day in every time zone (model.EndOfDay). */
export function deadlineFromInput(v: string): string {
  return v.endsWith("T00:00") ? v.slice(0, 10) + endOfDaySuffix : fromLocalInput(v);
}
