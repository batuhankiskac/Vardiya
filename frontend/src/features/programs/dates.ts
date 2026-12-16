// Window dates are local calendar days ("YYYY-MM-DD"); parse them as local, never UTC.

export function parseDay(s: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  if (!m) return null;
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
}

export function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

const fmt = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short" });
const fmtYear = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short", year: "numeric" });

export function dayLabel(s: string, withYear = false): string {
  const d = parseDay(s);
  return d ? (withYear ? fmtYear : fmt).format(d) : "";
}

/** "27 Şub – 31 Mar", "27 Şub'den itibaren", "31 Mar'a kadar" or "". */
export function rangeLabel(open: string, close: string): string {
  if (open && close) return `${dayLabel(open)} – ${dayLabel(close)}`;
  if (open) return `${dayLabel(open)} itibaren`;
  if (close) return `${dayLabel(close)} tarihine kadar`;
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
