import type { ReactNode } from "react";

interface Props {
  icon?: ReactNode;
  title: string;
  hint?: string;
  /** Primary and secondary actions, rendered as buttons by the caller. */
  children?: ReactNode;
}

/** Centered empty state: what is missing and what to do about it. */
export function EmptyState({ icon, title, hint, children }: Props) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-2 px-6 py-8 text-center">
      {icon && <div className="text-subtle">{icon}</div>}
      <div className="text-[13px] font-medium">{title}</div>
      {hint && <p className="max-w-[300px] text-[12px] leading-relaxed text-muted">{hint}</p>}
      {children && <div className="mt-1 flex flex-wrap items-center justify-center gap-2">{children}</div>}
    </div>
  );
}
