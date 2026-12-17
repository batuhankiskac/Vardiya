import type { ReactNode } from "react";

export function Kbd({ children }: { children: ReactNode }) {
  return (
    <kbd className="inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-sm border border-grid-strong/60 bg-field px-1 font-sans text-[11px] font-semibold text-muted">
      {children}
    </kbd>
  );
}
