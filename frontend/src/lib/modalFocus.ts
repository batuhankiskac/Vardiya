import { useEffect, useRef, type RefObject } from "react";

/** Open modals, the newest last, with the elements that had the focus before each one. */
let stack: Array<{ panel: HTMLElement; back: Element[] }> = [];

const isShown = (e: Element) => e.getClientRects().length > 0;

/** The elements Tab can reach inside the panel, in order. */
function tabStops(panel: HTMLElement): HTMLElement[] {
  return [...panel.querySelectorAll<HTMLElement>("a[href], button, input, select, textarea, summary, [tabindex]")].filter(
    (e) => e.tabIndex >= 0 && !e.matches(":disabled") && isShown(e),
  );
}

/**
 * Keyboard focus of a modal: it moves into the panel when the modal opens (an
 * autoFocus field wins), Tab stays inside, and closing gives it back to the
 * control that opened the modal. The panel needs tabIndex={-1}.
 */
export function useModalFocus(panel: RefObject<HTMLElement | null>, open: boolean): void {
  // Read while rendering: an autoFocus field takes the focus before effects run.
  const before = useRef<Element[]>([]);
  const wasOpen = useRef(false);
  if (open && !wasOpen.current) {
    const el = document.activeElement;
    // Opened from another modal that closes now (the command palette): go back to where that one was opened.
    const outer = stack.find((m) => m.panel.contains(el));
    before.current = [...(el && el !== document.body ? [el] : []), ...(outer?.back ?? [])];
  }
  wasOpen.current = open;

  useEffect(() => {
    const el = panel.current;
    if (!open || !el) return;
    const back = before.current;
    stack.push({ panel: el, back });
    if (!el.contains(document.activeElement)) el.focus({ preventScroll: true });
    let last: Element | null = null; // a button that disables itself loses the focus: Tab goes on from there
    const onFocus = (e: FocusEvent) => void (last = e.target as Element);
    el.addEventListener("focusin", onFocus);
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Tab" || e.defaultPrevented || stack.filter((m) => isShown(m.panel)).pop()?.panel !== el) return;
      const stops = tabStops(el);
      const at = document.activeElement;
      const edge = e.shiftKey ? stops[0] : stops[stops.length - 1];
      if (edge && at !== edge && at !== el && el.contains(at)) return;
      if (edge && at === el && !e.shiftKey) return; // the browser goes to the first one
      e.preventDefault();
      if (last?.isConnected && last !== el && (!at || at === document.body)) {
        const from = last;
        const side = (s: Element) => from.compareDocumentPosition(s);
        const next = e.shiftKey ? stops.filter((s) => side(s) & Node.DOCUMENT_POSITION_PRECEDING).pop() : stops.find((s) => side(s) & Node.DOCUMENT_POSITION_FOLLOWING);
        if (next) return next.focus();
      }
      (e.shiftKey ? stops[stops.length - 1] : stops[0])?.focus();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      el.removeEventListener("focusin", onFocus);
      stack = stack.filter((m) => m.panel !== el);
      const now = document.activeElement;
      if (now && now !== document.body && !el.contains(now)) return; // the focus already went on
      (back.find((b) => b.isConnected && isShown(b)) as HTMLElement | undefined)?.focus({ preventScroll: true });
    };
  }, [panel, open]);
}
