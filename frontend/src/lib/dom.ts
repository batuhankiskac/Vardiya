/**
 * For a button whose row leaves at the first click: the second one of a double
 * click would land on the job that takes its place.
 */
export const once = (fn: () => void) => (e: { detail: number }) => {
  if (e.detail < 2) fn();
};

/** True when the event target is a text-entry control: global shortcuts must not steal typing. */
export function isTyping(e: KeyboardEvent): boolean {
  const t = e.target as HTMLElement | null;
  // A checkbox keeps the focus after a click but takes no text.
  if (t instanceof HTMLInputElement && ["checkbox", "radio", "button"].includes(t.type)) return false;
  return !!t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable);
}
