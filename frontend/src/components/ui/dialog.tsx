import { useEffect, type ReactNode } from "react";
import { X } from "lucide-react";
import { cn } from "../../lib/cn";

interface DialogProps {
  open: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  className?: string;
}

/** Minimal modal: backdrop click and Escape close it. */
export function Dialog({ open, title, onClose, children, className }: DialogProps) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center bg-black/40 pt-[14vh]" onMouseDown={onClose}>
      <div
        role="dialog"
        aria-label={title}
        className={cn("w-[520px] max-w-[92vw] rounded-lg border border-border bg-elevated shadow-xl", className)}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="flex h-10 items-center justify-between border-b border-border px-4">
          <h2 className="text-[13px] font-semibold">{title}</h2>
          <button type="button" onClick={onClose} className="text-muted hover:text-fg cursor-default" aria-label="Kapat">
            <X size={15} />
          </button>
        </div>
        <div className="p-4">{children}</div>
      </div>
    </div>
  );
}
