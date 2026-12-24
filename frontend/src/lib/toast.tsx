import { useSyncExternalStore } from "react";
import { AlertCircle, CheckCircle2, Info, X } from "lucide-react";
import { cn } from "./cn";
import { useT } from "../i18n";

export type ToastTone = "info" | "success" | "error";

export interface ToastItem {
  id: number;
  text: string;
  tone: ToastTone;
}

let items: ToastItem[] = [];
let nextId = 1;
const listeners = new Set<() => void>();

function emit() {
  for (const l of listeners) l();
}

export function dismissToast(id: number): void {
  items = items.filter((t) => t.id !== id);
  emit();
}

/** Show a transient message at the bottom right. Errors stay a little longer. */
export function toast(text: string, tone: ToastTone = "info"): void {
  const id = nextId++;
  items = [...items.slice(-3), { id, text, tone }];
  emit();
  setTimeout(() => dismissToast(id), tone === "error" ? 9000 : 5000);
}

const icons = { info: Info, success: CheckCircle2, error: AlertCircle } as const;
const toneClass: Record<ToastTone, string> = { info: "text-lacivert", success: "text-ok", error: "text-risk" };

/** Mount once near the root. atTop: the setup wizard has its buttons at the bottom. */
export function Toaster({ atTop = false }: { atTop?: boolean }) {
  const t = useT();
  const list = useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => items,
  );
  if (list.length === 0) return null;
  return (
    <div className={cn("pointer-events-none fixed right-3 z-[70] flex flex-col items-end gap-2", atTop ? "top-11" : "bottom-9")} aria-live="polite">
      {list.map((item) => {
        const Icon = icons[item.tone];
        return (
          <div
            key={item.id}
            role="status"
            className="anim-pop pointer-events-auto flex max-w-[380px] items-start gap-2 rounded-lg border border-grid bg-sheet px-3 py-2 text-[13px] shadow-pop"
          >
            <Icon size={14} className={cn("mt-0.5 shrink-0", toneClass[item.tone])} />
            <span className="min-w-0 flex-1 break-words">{item.text}</span>
            <button type="button" onClick={() => dismissToast(item.id)} className="cursor-default text-subtle hover:text-fg" aria-label={t("common.close")}>
              <X size={12} />
            </button>
          </div>
        );
      })}
    </div>
  );
}
