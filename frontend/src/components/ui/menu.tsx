import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { cn } from "../../lib/cn";
import { Button } from "./button";

export interface MenuItem {
  label: string;
  icon: ReactNode;
  title?: string;
  onClick: () => void;
}

interface Props {
  items: MenuItem[];
  trigger: ReactNode;
  title?: string;
  size?: "sm";
  /** Side and width of the popup. */
  className?: string;
}

/**
 * A button with a menu. While it is open its keys are its own: the arrows move
 * between the items and no shortcut of the screen below runs.
 */
export function Menu({ items, trigger, title, size, className }: Props) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open) return;
    const away = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (ref.current?.contains(document.activeElement)) ref.current.querySelector("button")?.focus();
      setOpen(false);
    };
    window.addEventListener("mousedown", away);
    window.addEventListener("keydown", esc);
    return () => {
      window.removeEventListener("mousedown", away);
      window.removeEventListener("keydown", esc);
    };
  }, [open]);

  const onKeyDown = (e: KeyboardEvent) => {
    if (!open || e.key === "Escape" || e.ctrlKey || e.metaKey || e.altKey) return;
    e.stopPropagation();
    if (e.key === "Tab") {
      setOpen(false);
      return;
    }
    const all = [...(ref.current?.querySelectorAll<HTMLElement>("[role=menuitem]") ?? [])];
    const at = all.indexOf(document.activeElement as HTMLElement);
    const to = { ArrowDown: at + 1, ArrowUp: at < 0 ? all.length - 1 : at - 1, Home: 0, End: all.length - 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    all[(to + all.length) % all.length]?.focus();
  };

  return (
    <span ref={ref} className="relative" onKeyDown={onKeyDown}>
      <Button size={size} variant="ghost" active={open} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen((o) => !o)} title={title}>
        {trigger}
      </Button>
      {open && (
        <div role="menu" className={cn("anim-pop absolute z-30 rounded-lg border border-grid bg-sheet py-1 shadow-pop", size === "sm" ? "top-7" : "top-8", className)}>
          {items.map((it) => (
            <button
              key={it.label}
              type="button"
              role="menuitem"
              title={it.title}
              className="flex h-8 w-full cursor-default items-center gap-2 px-3 text-left text-[13px] hover:bg-hover"
              onClick={() => {
                ref.current?.querySelector("button")?.focus(); // the item goes away; a dialog gives the focus back here
                setOpen(false);
                it.onClick();
              }}
            >
              <span className="text-muted">{it.icon}</span>
              {it.label}
            </button>
          ))}
        </div>
      )}
    </span>
  );
}
