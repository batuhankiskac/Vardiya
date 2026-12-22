import { useEffect, type ReactNode } from "react";
import { X } from "lucide-react";
import { cn } from "../../lib/cn";
import { useT } from "../../i18n";

interface DialogProps {
  open: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  className?: string;
}

/** Minimal modal: backdrop click and Escape close it. */
export function Dialog({ open, title, onClose, children, className }: DialogProps) {
  const t = useT();
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && !e.defaultPrevented && onClose();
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
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={cn("anim-pop w-[520px] max-w-[92vw] rounded-lg border border-grid bg-sheet shadow-pop", className)}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="flex h-11 items-center justify-between border-b border-grid pr-2 pl-4">
          <h2 className="text-[15px] font-bold">{title}</h2>
          <button type="button" onClick={onClose} className="flex h-7 w-7 cursor-default items-center justify-center rounded-sm text-muted hover:bg-hover hover:text-ink" aria-label={t("common.close")}>
            <X size={15} />
          </button>
        </div>
        <div className="p-4">{children}</div>
      </div>
    </div>
  );
}
