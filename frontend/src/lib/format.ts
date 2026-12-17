const rtf = new Intl.RelativeTimeFormat("tr", { numeric: "auto" });
const dateFmt = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short", year: "numeric" });
const dateTimeFmt = new Intl.DateTimeFormat("tr-TR", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

function parse(iso: string): Date | null {
  if (!iso) return null;
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** "3 gün önce", "dün", "2 saat önce"; "" for empty input. */
export function relativeTime(iso: string, now = Date.now()): string {
  const d = parse(iso);
  if (!d) return "";
  const sec = Math.round((d.getTime() - now) / 1000);
  const abs = Math.abs(sec);
  if (abs < 60) return "az önce";
  if (abs < 3600) return rtf.format(Math.round(sec / 60), "minute");
  if (abs < 86400) return rtf.format(Math.round(sec / 3600), "hour");
  if (abs < 86400 * 30) return rtf.format(Math.round(sec / 86400), "day");
  if (abs < 86400 * 365) return rtf.format(Math.round(sec / (86400 * 30)), "month");
  return rtf.format(Math.round(sec / (86400 * 365)), "year");
}

export function formatDate(iso: string): string {
  const d = parse(iso);
  return d ? dateFmt.format(d) : "";
}

export function formatDateTime(iso: string): string {
  const d = parse(iso);
  return d ? dateTimeFmt.format(d) : "";
}

/** Short duration for fetch timings: "850 ms", "3,2 sn". */
export function formatDuration(ms: number): string {
  if (!ms) return "";
  if (ms < 1000) return `${ms} ms`;
  return `${(ms / 1000).toLocaleString("tr-TR", { maximumFractionDigits: 1 })} sn`;
}

/** Compact age for dense list columns: "şimdi", "12 dk", "5 sa", "3 gün", "5 ay", "2 yıl". */
export function shortAge(iso: string, now = Date.now()): string {
  const d = parse(iso);
  if (!d) return "";
  const sec = Math.max(0, Math.round((now - d.getTime()) / 1000));
  if (sec < 60) return "şimdi";
  if (sec < 3600) return `${Math.round(sec / 60)} dk`;
  if (sec < 86400) return `${Math.round(sec / 3600)} sa`;
  if (sec < 86400 * 30) return `${Math.round(sec / 86400)} gün`;
  if (sec < 86400 * 365) return `${Math.round(sec / (86400 * 30))} ay`;
  return `${Math.round(sec / (86400 * 365))} yıl`;
}

/** Full date and time for tooltips. */
export function fullDateTime(iso: string): string {
  const d = parse(iso);
  return d ? `${dateFmt.format(d)} ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}` : "";
}
