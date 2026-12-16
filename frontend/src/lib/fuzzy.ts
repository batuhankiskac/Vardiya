/** Lower-case and fold Turkish letters so "istanbul" finds "İstanbul" and "cekme" finds "çekme". */
export function fold(s: string): string {
  return s
    .replace(/İ/g, "i")
    .replace(/I/g, "ı")
    .toLowerCase()
    .replace(/ı/g, "i")
    .replace(/ş/g, "s")
    .replace(/ğ/g, "g")
    .replace(/ü/g, "u")
    .replace(/ö/g, "o")
    .replace(/ç/g, "c");
}

function tokenScore(token: string, text: string): number | null {
  const at = text.indexOf(token);
  if (at === 0) return 100;
  if (at > 0) return text[at - 1] === " " ? 80 : 60;
  // Subsequence match ("tcek" -> "tümünü çek"), weaker the more spread out.
  let pos = -1;
  let gaps = 0;
  for (const ch of token) {
    const next = text.indexOf(ch, pos + 1);
    if (next < 0) return null;
    if (pos >= 0) gaps += next - pos - 1;
    pos = next;
  }
  return Math.max(5, 40 - gaps);
}

/**
 * Fuzzy score of a query against a text, or null when it does not match.
 * Every whitespace-separated query word must match (substring beats
 * subsequence; word starts beat mid-word); higher is better.
 */
export function fuzzyScore(query: string, text: string): number | null {
  const tokens = fold(query).split(/\s+/).filter(Boolean);
  if (tokens.length === 0) return 0;
  const hay = fold(text);
  let total = 0;
  for (const t of tokens) {
    const s = tokenScore(t, hay);
    if (s === null) return null;
    total += s;
  }
  // Shorter texts rank above long ones for the same match quality.
  return total - Math.min(hay.length, 60) / 100;
}
