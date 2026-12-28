import { useEffect, useLayoutEffect, useRef } from "react";

/**
 * A pressed button that is disabled while its work runs drops the keyboard focus onto the
 * page. It gets it back afterwards, unless the user went elsewhere. The work may have drawn
 * it anew ("Regenerate CV"); when it is gone ("Mark as ready") the first button of its row
 * takes the focus.
 */
export function useFocusBack(busy: boolean) {
  const pressed = useRef<{ button: HTMLButtonElement; row: HTMLElement | null } | null>(null);
  const focused = useRef<EventTarget | null>(null);
  useEffect(() => {
    const note = (e: FocusEvent) => void (focused.current = e.target);
    document.addEventListener("focusin", note);
    return () => document.removeEventListener("focusin", note);
  }, []);
  useLayoutEffect(() => {
    if (busy) {
      // In a fieldset that was disabled the button has lost the focus already.
      const at = document.activeElement === document.body ? focused.current : document.activeElement;
      pressed.current = at instanceof HTMLButtonElement && at.matches(":disabled") ? { button: at, row: at.parentElement } : null;
      return;
    }
    const last = pressed.current;
    pressed.current = null;
    if (!last || (document.activeElement && document.activeElement !== document.body)) return;
    const again = last.button.isConnected ? last.button : [...document.querySelectorAll<HTMLButtonElement>("button:enabled")].find((b) => b.textContent === last.button.textContent);
    (again ?? last.row?.querySelector<HTMLButtonElement>("button:enabled"))?.focus({ preventScroll: true });
  }, [busy]);
}
