import { useEffect, useRef, useSyncExternalStore } from "react";
import { Button } from "../components/ui/button";
import { useT } from "../i18n";
import { useModalFocus } from "./modalFocus";

interface Question {
  text: string;
  action: string;
  answer: (ok: boolean) => void;
}

let question: Question | null = null;
const listeners = new Set<() => void>();

function set(q: Question | null) {
  question?.answer(false);
  question = q;
  for (const l of listeners) l();
}

/**
 * Asks a yes/no question. window.confirm cannot be used: the macOS webview has
 * no handler for it and answers "no" without showing anything.
 */
export function confirmAction(text: string, action: string): Promise<boolean> {
  return new Promise((answer) => set({ text, action, answer }));
}

function answer(ok: boolean) {
  const q = question;
  question = null;
  set(null);
  q?.answer(ok);
}

/** Mount once near the root. */
export function ConfirmHost() {
  const t = useT();
  const q = useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => question,
  );
  const panel = useRef<HTMLDivElement>(null);
  useModalFocus(panel, q !== null);
  useEffect(() => {
    if (!q) return;
    // Before the dialog below, which would close on the same Escape.
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopImmediatePropagation();
      answer(false);
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [q]);
  if (!q) return null;
  return (
    <div className="anim-fade fixed inset-0 z-[60] flex items-start justify-center bg-[var(--scrim)] pt-[18vh]" onMouseDown={() => answer(false)}>
      <div ref={panel} tabIndex={-1} role="alertdialog" aria-modal="true" aria-label={q.text} className="anim-pop w-[420px] max-w-[92vw] rounded-lg border border-grid bg-sheet p-4 shadow-pop focus-visible:outline-none" onMouseDown={(e) => e.stopPropagation()}>
        <p className="text-[13px]">{q.text}</p>
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="ghost" onClick={() => answer(false)}>
            {t("common.cancel")}
          </Button>
          <Button autoFocus variant="primary" onClick={() => answer(true)}>
            {q.action}
          </Button>
        </div>
      </div>
    </div>
  );
}
