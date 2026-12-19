// Turkish-style salary formatting shared by the Maaşlar tab and the job detail.

const nf = new Intl.NumberFormat("tr-TR", { maximumFractionDigits: 0 });

const symbols: Record<string, string> = { TRY: "₺", EUR: "€", USD: "$", GBP: "£" };
const periods: Record<string, string> = { month: "ay", year: "yıl", hour: "saat", day: "gün" };

/** "35.000 ₺": a whole amount with the currency after it, Turkish style. */
export function formatAmount(v: number, currency: string): string {
  return `${nf.format(v)} ${symbols[currency] ?? currency}`;
}

/** "35.000 – 45.000 ₺ / ay, net" from the parsed salary fields of a job; "" when none. */
export function formatSalary(min: number | null | undefined, max: number | null | undefined, currency: string, period: string, net: boolean | null | undefined): string {
  if (min == null || !currency) return "";
  const hi = max ?? min;
  const sym = symbols[currency] ?? currency;
  const amount = hi === min ? `${nf.format(min)} ${sym}` : `${nf.format(min)} – ${nf.format(hi)} ${sym}`;
  const per = periods[period] ? ` / ${periods[period]}` : "";
  const kind = net == null ? "" : net ? ", net" : ", brüt";
  return amount + per + kind;
}
