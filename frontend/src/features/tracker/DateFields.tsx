import { useEffect, useRef, useState } from "react";
import { fmtDate, useT } from "../../i18n";
import { useWantedDay } from "../../lib/wantedDay";

/**
 * Locale-independent date pickers built from native selects.
 * `<input type="date">` / `type="datetime-local"` follow the OS locale inside the
 * Wails webview, not the UI language (see docs/I18N.md), so they are not used.
 * Values keep the same formats the inputs had: "YYYY-MM-DD" and "YYYY-MM-DDTHH:mm";
 * "" means no date.
 */

const pad = (n: number | string) => String(n).padStart(2, "0");
const selectClass = "h-7 rounded-sm border border-grid-strong/70 bg-field px-1.5 text-[13px] text-ink tabular-nums focus:border-lacivert";

interface Parts {
  y: string;
  m: string;
  d: string;
}

function parseDate(v: string): Parts {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(v);
  return m ? { y: m[1], m: String(Number(m[2])), d: String(Number(m[3])) } : { y: "", m: "", d: "" };
}

const daysIn = (y: number, m: number) => new Date(y, m, 0).getDate();

/** Day / month / year selects. Emits "YYYY-MM-DD" once all three are chosen, "" when one of them is cleared. */
export function DateSelect({ value, onChange, label, className, fillYear }: { value: string; onChange: (v: string) => void; label: string; className?: string; /** Day and month alone mean the next such day. */ fillYear?: boolean }) {
  const t = useT();
  const [p, setP] = useState<Parts>(parseDate(value));
  // The year came from here, not from the user: it follows the day and the month.
  const filled = useRef(false);
  // The value this control last sent: getting it back must not wipe a half-chosen date.
  const sent = useRef(value);
  useEffect(() => {
    if (value === sent.current) return;
    sent.current = value;
    filled.current = false;
    setP(parseDate(value));
  }, [value]);

  const wanted = useWantedDay();
  const update = (next: Parts, byYear = false) => {
    let v = "";
    if (byYear) filled.current = false;
    if (fillYear && !byYear && (filled.current || (!p.y && !next.y)) && next.m && next.d) {
      filled.current = true;
      const today = new Date();
      const day = wanted.want(next.d);
      const past = Number(next.m) * 100 + day < (today.getMonth() + 1) * 100 + today.getDate();
      let y = today.getFullYear() + (past ? 1 : 0);
      while (next.m === "2" && day === 29 && daysIn(y, 2) < 29) y++;
      next = { ...next, y: String(y) };
    }
    if (next.y && next.m && next.d) {
      const day = wanted.fit(next.y, next.m, next.d);
      next = { ...next, d: String(day) };
      v = `${next.y}-${pad(next.m)}-${pad(day)}`;
    }
    setP(next);
    if (v !== value) {
      sent.current = v;
      onChange(v);
    }
  };

  const now = new Date().getFullYear();
  const known = p.y ? Number(p.y) : now;
  const years: number[] = [];
  for (let y = Math.min(now - 1, known); y <= Math.max(now + 5, known); y++) years.push(y);
  const maxDay = p.y && p.m ? daysIn(filled.current ? 2000 : Number(p.y), Number(p.m)) : 31;

  return (
    <span className={className ?? "flex items-center gap-1"} role="group" aria-label={label} onBlur={wanted.onBlur}>
      <select className={selectClass} value={p.d} onChange={(e) => (wanted.forget(), update({ ...p, d: e.target.value }))} aria-label={`${label}: ${t("tracker.date.day")}`}>
        <option value="">{t("tracker.date.day")}</option>
        {Array.from({ length: maxDay }, (_, i) => (
          <option key={i + 1} value={String(i + 1)}>
            {i + 1}
          </option>
        ))}
      </select>
      <select className={selectClass} value={p.m} onChange={(e) => update({ ...p, m: e.target.value })} aria-label={`${label}: ${t("tracker.date.month")}`}>
        <option value="">{t("tracker.date.month")}</option>
        {Array.from({ length: 12 }, (_, i) => (
          <option key={i + 1} value={String(i + 1)}>
            {fmtDate(new Date(2000, i, 1), { month: "short" })}
          </option>
        ))}
      </select>
      <select className={selectClass} value={p.y} onChange={(e) => update({ ...p, y: e.target.value }, true)} aria-label={`${label}: ${t("tracker.date.year")}`}>
        <option value="">{t("tracker.date.year")}</option>
        {years.map((y) => (
          <option key={y} value={String(y)}>
            {y}
          </option>
        ))}
      </select>
    </span>
  );
}

const hours = Array.from({ length: 24 }, (_, i) => pad(i));
const minuteSteps = Array.from({ length: 12 }, (_, i) => pad(i * 5));

/** Date selects plus a 24-hour clock. Value "YYYY-MM-DDTHH:mm" (local time), "" when the date is empty. */
export function DateTimeSelect({ value, onChange, label }: { value: string; onChange: (v: string) => void; label: string }) {
  const cleared = useRef("00:00"); // the time to restore when a cleared date is picked again
  const [date = "", time = cleared.current] = value.split("T");
  const [h = "00", m = "00"] = time.split(":");
  const minutes = minuteSteps.includes(m) ? minuteSteps : [...minuteSteps, m].sort();
  const emit = (d: string, hh: string, mm: string) => {
    cleared.current = `${hh}:${mm}`;
    onChange(d ? `${d}T${hh}:${mm}` : "");
  };
  return (
    <span className="flex flex-wrap items-center gap-1.5" role="group" aria-label={label}>
      <DateSelect value={date} onChange={(d) => emit(d, h, m)} label={label} fillYear />
      <span className="flex items-center gap-0.5">
        <select className={selectClass} value={h} disabled={!date} onChange={(e) => emit(date, e.target.value, m)} aria-label={`${label} (hh)`}>
          {hours.map((x) => (
            <option key={x} value={x}>
              {x}
            </option>
          ))}
        </select>
        <span>:</span>
        <select className={selectClass} value={m} disabled={!date} onChange={(e) => emit(date, h, e.target.value)} aria-label={`${label} (mm)`}>
          {minutes.map((x) => (
            <option key={x} value={x}>
              {x}
            </option>
          ))}
        </select>
      </span>
    </span>
  );
}
