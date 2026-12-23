/**
 * Locale-aware formatting. Use these instead of hard-coded "tr-TR"
 * (toLocaleString, Intl.*). Formatters are cached per locale + options.
 * Note: numbers group per locale ("2.294" / "2,294"), so never pass years or
 * IDs through fmtNumber.
 */
import { getLocale, intlLocale } from "./index";

const cache = new Map<string, unknown>();
function cached<T>(kind: string, opts: object | undefined, make: (tag: string) => T): T {
  const tag = intlLocale();
  const k = `${kind}|${tag}|${opts ? JSON.stringify(opts) : ""}`;
  let v = cache.get(k) as T | undefined;
  if (v === undefined) cache.set(k, (v = make(tag)));
  return v;
}

function toDate(d: Date | string | number): Date | null {
  const x = d instanceof Date ? d : new Date(d);
  return Number.isNaN(x.getTime()) ? null : x;
}

/** 2294 -> "2.294" (tr) / "2,294" (en). */
export function fmtNumber(n: number, opts?: Intl.NumberFormatOptions): string {
  return cached("n", opts, (tag) => new Intl.NumberFormat(tag, opts)).format(n);
}

/** One-decimal number: 3.25 -> "3,3" / "3.3". */
export function fmtDecimal(n: number, maxFraction = 1): string {
  return fmtNumber(n, { maximumFractionDigits: maxFraction });
}

/** 0.42 -> "%42" (tr) / "42%" (en). */
export function fmtPercent(ratio: number, maxFraction = 0): string {
  return fmtNumber(ratio, { style: "percent", maximumFractionDigits: maxFraction });
}

const currencySymbols: Record<string, string> = { TRY: "₺", EUR: "€", USD: "$", GBP: "£" };

/**
 * Amount with a currency symbol: "35.000 ₺" (tr, symbol after) / "₺35,000"
 * (en, symbol before), whole unless `opts` says otherwise. Unknown codes are
 * written out ("35.000 CHF").
 */
export function fmtCurrency(amount: number, currency: string, opts: Intl.NumberFormatOptions = { maximumFractionDigits: 0 }): string {
  const num = fmtNumber(amount, opts);
  const sym = currencySymbols[currency];
  if (!sym) return `${num} ${currency}`;
  return getLocale() === "tr" ? `${num} ${sym}` : `${sym}${num}`;
}

/** Date with explicit Intl options; "" for an invalid/empty input. */
export function fmtDate(d: Date | string | number, opts: Intl.DateTimeFormatOptions = { day: "numeric", month: "short", year: "numeric" }): string {
  if (d === "") return "";
  const x = toDate(d);
  return x ? cached("d", opts, (tag) => new Intl.DateTimeFormat(tag, opts)).format(x) : "";
}

/** "3 gün önce" / "3 days ago": relative time with Intl.RelativeTimeFormat. */
export function fmtRelative(value: number, unit: Intl.RelativeTimeFormatUnit, opts: Intl.RelativeTimeFormatOptions = { numeric: "auto" }): string {
  return cached("r", opts, (tag) => new Intl.RelativeTimeFormat(tag, opts)).format(value, unit);
}

/** ISO-2 region code -> country name in the UI language ("TR" -> "Türkiye" / "Turkey"). */
export function fmtRegion(code: string): string {
  if (!code) return "";
  try {
    return cached("region", undefined, (tag) => new Intl.DisplayNames([tag], { type: "region" })).of(code.toUpperCase()) ?? code;
  } catch {
    return code;
  }
}

