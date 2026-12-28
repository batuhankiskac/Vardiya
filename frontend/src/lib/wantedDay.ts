import { useRef, type FocusEvent } from "react";

/**
 * The day of a date made of three selects. The arrow keys pass the shorter months
 * one by one, so a day cut to such a month comes back in a longer one, until the
 * user picks another day or leaves the date.
 */
export function useWantedDay() {
  const cut = useRef("");
  return {
    /** The day to show in this month; day is the one shown before. */
    fit(year: string, month: string, day: string): number {
      const want = cut.current || day;
      const last = new Date(Number(year), Number(month), 0).getDate();
      cut.current = Number(want) > last ? want : "";
      return Math.min(Number(want), last);
    },
    /** The day the user means; day is the one shown. */
    want: (day: string) => Number(cut.current || day),
    forget: () => void (cut.current = ""),
    onBlur: (e: FocusEvent<HTMLElement>) => {
      if (!e.currentTarget.contains(e.relatedTarget)) cut.current = "";
    },
  };
}
