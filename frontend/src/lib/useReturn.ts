import { useEffect, useRef } from "react";

/**
 * Reloads a screen when it becomes visible, and while it is left open: when the
 * window comes back and when a new day begins ("Today" is "Overdue" then).
 */
export function useReturn(active: boolean, reload: () => unknown): void {
  const run = useRef(reload);
  run.current = reload;
  useEffect(() => {
    if (!active) return;
    let day = new Date().toDateString();
    const again = () => {
      day = new Date().toDateString();
      void run.current();
    };
    const visible = () => document.visibilityState === "visible" && again();
    again();
    window.addEventListener("focus", again);
    document.addEventListener("visibilitychange", visible);
    const timer = window.setInterval(() => new Date().toDateString() !== day && again(), 60_000);
    return () => {
      window.removeEventListener("focus", again);
      document.removeEventListener("visibilitychange", visible);
      window.clearInterval(timer);
    };
  }, [active]);
}
