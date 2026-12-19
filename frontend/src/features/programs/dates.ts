import { fmtDate, t } from "../../i18n";

// Window dates are local calendar days ("YYYY-MM-DD"); parse them as local, never UTC.

export function parseDay(s: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  if (!m) return null;
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
}

export function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

export function dayLabel(s: string, withYear = false): string {
  const d = parseDay(s);
  return d ? fmtDate(d, withYear ? { day: "numeric", month: "short", year: "numeric" } : { day: "numeric", month: "short" }) : "";
}

/** "27 Şub – 31 Mar" / "27 Feb – 31 Mar", "from 27 Feb", "until 31 Mar" or "". */
export function rangeLabel(open: string, close: string): string {
  if (open && close) return `${dayLabel(open)} – ${dayLabel(close)}`;
  if (open) return t("programs.range.from", { date: dayLabel(open) });
  if (close) return t("programs.range.until", { date: dayLabel(close) });
  return "";
}

/** Fraction (0..1) of d inside [from, to); clamps. */
export function fraction(d: Date, from: Date, to: Date): number {
  const f = (d.getTime() - from.getTime()) / (to.getTime() - from.getTime());
  return Math.min(1, Math.max(0, f));
}

/** Whole days from today to the day s (negative = past); null if unparsable. */
export function daysUntil(s: string, now = new Date()): number | null {
  const d = parseDay(s);
  if (!d) return null;
  return Math.round((d.getTime() - startOfDay(now).getTime()) / 86400000);
}
