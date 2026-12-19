// Salary formatting shared by the salary tab and the job detail, in the current UI language.
import { dict, fmtCurrency, fmtNumber } from "../i18n";

/** "35.000 ₺" (tr) / "₺35,000" (en): a whole amount with its currency. */
export function formatAmount(v: number, currency: string): string {
  return fmtCurrency(v, currency);
}

/** "35.000 – 45.000 ₺ / ay, net" from the parsed salary fields of a job; "" when none. */
export function formatSalary(min: number | null | undefined, max: number | null | undefined, currency: string, period: string, net: boolean | null | undefined): string {
  if (min == null || !currency) return "";
  const hi = max ?? min;
  const l = dict().labels;
  // A range keeps the symbol once: format the upper bound with it, the lower bound as a bare number.
  const amount = hi === min ? fmtCurrency(min, currency) : rangeText(min, hi, currency);
  const periods = l.salaryPeriod as Record<string, string>;
  const per = periods[period] ? ` / ${periods[period]}` : "";
  const kind = net == null ? "" : `, ${net ? l.salaryNet : l.salaryGross}`;
  return amount + per + kind;
}

function rangeText(lo: number, hi: number, currency: string): string {
  const hiText = fmtCurrency(hi, currency);
  const loText = fmtNumber(lo, { maximumFractionDigits: 0 });
  const hiNum = fmtNumber(hi, { maximumFractionDigits: 0 });
  // "35.000 – 45.000 ₺" (symbol after) or "₺35,000 – 45,000" (symbol before).
  return hiText.startsWith(hiNum) ? `${loText} – ${hiText}` : hiText.replace(hiNum, `${loText} – ${hiNum}`);
}
