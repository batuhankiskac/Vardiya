import { useEffect, useRef, type ReactNode } from "react";
import { X } from "lucide-react";
import { cn } from "../../lib/cn";
import { useModalFocus } from "../../lib/modalFocus";
import { useT } from "../../i18n";

interface DialogProps {
  open: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  className?: string;
}

/** The modal on top, if any. Dialogs of a screen that is hidden right now stay mounted and do not count. */
export function topDialog(): Element | undefined {
  return [...document.querySelectorAll('[aria-modal="true"]')].filter((d) => d.getClientRects().length > 0).pop();
}

/** Minimal modal: backdrop click and Escape close it. */
export function Dialog({ open, title, onClose, children, className }: DialogProps) {
  const t = useT();
  const panel = useRef<HTMLDivElement>(null);
  useModalFocus(panel, open);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented || topDialog() !== panel.current) return;
      e.preventDefault(); // one press closes one dialog
      onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);
  if (!open) return null;
  return (
    // Scrolls when the dialog is taller than the window; a press on the scrollbar must not close it.
    <div
      className="anim-fade fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-[var(--scrim)] pt-[12vh] pb-4"
      onMouseDown={(e) => e.clientX < e.currentTarget.clientWidth && onClose()}
    >
      <div
        ref={panel}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={cn("anim-pop w-[520px] max-w-[92vw] rounded-lg border border-grid bg-sheet shadow-pop focus-visible:outline-none", className)}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="flex min-h-11 items-center justify-between gap-2 border-b border-grid py-1.5 pr-2 pl-4">
          <h2 className="min-w-0 text-[15px] font-bold break-words">{title}</h2>
          <button type="button" onClick={onClose} className="flex h-7 w-7 shrink-0 cursor-default items-center justify-center rounded-sm text-muted hover:bg-hover hover:text-ink" aria-label={t("common.close")}>
            <X size={15} />
          </button>
        </div>
        <div className="p-4">{children}</div>
      </div>
    </div>
  );
}
