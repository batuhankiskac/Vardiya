import type { ReactNode } from "react";

interface Props {
  icon?: ReactNode;
  title: string;
  hint?: string;
  /** Primary and secondary actions, rendered as buttons by the caller. */
  children?: ReactNode;
}

/** Empty state: what is missing and what to do next. A left-aligned block, centred in the pane. */
export function EmptyState({ icon, title, hint, children }: Props) {
  return (
    <div className="flex flex-1 items-center justify-center px-8 py-8">
      <div className="flex max-w-[46ch] flex-col items-start gap-2 border-l-2 border-grid pl-4">
        {icon && <div className="text-subtle">{icon}</div>}
        <div className="text-[15px] font-semibold">{title}</div>
        {hint && <p className="text-[13px] leading-relaxed text-muted">{hint}</p>}
        {children && <div className="mt-1 flex flex-wrap items-center gap-2">{children}</div>}
      </div>
    </div>
  );
}
