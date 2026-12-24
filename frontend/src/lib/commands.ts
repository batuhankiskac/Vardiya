import { useEffect, useRef } from "react";

/**
 * A tiny in-window command bus. The palette (and Settings) fire commands
 * that the owning screen handles with its own state, so the palette needs no
 * knowledge of inbox internals (filters, confirmation bars).
 *
 * A command fired while nobody listens is not lost: it waits in a queue and
 * is delivered when a handler subscribes (a screen that mounts later, e.g.
 * after a conditional render). Screens that stay mounted, as the inbox does,
 * take the command immediately, as before.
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
/** Commands fired before their handler subscribed, per name. */
const pending = new Map<CommandName, number>();
/** Active subscribers per name, so emit knows whether anyone is listening. */
const subscribers = new Map<CommandName, number>();

export function emitCommand(name: CommandName): void {
  if ((subscribers.get(name) ?? 0) === 0) {
    pending.set(name, (pending.get(name) ?? 0) + 1);
    return;
  }
  target.dispatchEvent(new Event(name));
}

/** Subscribe for the lifetime of the component; the handler may change freely. */
export function useCommand(name: CommandName, handler: () => void): void {
  const ref = useRef(handler);
  ref.current = handler;
  useEffect(() => {
    const fn = () => ref.current();
    target.addEventListener(name, fn);
    subscribers.set(name, (subscribers.get(name) ?? 0) + 1);
    // Deliver what was fired before this screen mounted.
    const queued = pending.get(name) ?? 0;
    if (queued > 0) {
      pending.delete(name);
      for (let i = 0; i < queued; i++) fn();
    }
    return () => {
      target.removeEventListener(name, fn);
      subscribers.set(name, (subscribers.get(name) ?? 1) - 1);
    };
  }, [name]);
}
