import { useEffect, useRef } from "react";

/**
 * A tiny in-window command bus. The palette (and Settings) fire commands
 * that the owning screen handles with its own state, so the palette needs no
 * knowledge of inbox internals (filters, confirmation bars).
 */
export type CommandName =
  | "match-filtered" // MatchBar: confirm + run matching on the current list
  | "extract-filtered" // ExtractBar: confirm + extract the current list
  | "add-url" // ExtractBar: open "URL ile ekle"
  | "email-import" // ExtractBar: open "E-posta ile ekle"
  | "focus-search" // InboxPage: focus the search box
  | "inbox-home" // InboxPage: back from a jump to one job
  | "open-onboarding" // App: reopen the first-run wizard
  | "saved-searches-changed" // App: reload the saved views
  | "save-view"; // InboxPage: open the "save this filter" dialog

const target = new EventTarget();

export function emitCommand(name: CommandName): void {
  target.dispatchEvent(new Event(name));
}

/** Subscribe for the lifetime of the component; the handler may change freely. */
export function useCommand(name: CommandName, handler: () => void): void {
  const ref = useRef(handler);
  ref.current = handler;
  useEffect(() => {
    const fn = () => ref.current();
    target.addEventListener(name, fn);
    return () => target.removeEventListener(name, fn);
  }, [name]);
}
