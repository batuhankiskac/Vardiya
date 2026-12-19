import type { ReactNode } from "react";
import { Button } from "./ui/button";

interface Props {
  icon?: ReactNode;
  title: string;
  hint?: string;
  /**
   * The one next step, rendered as the primary button. Every empty state should
   * name what to do next; pass this instead of hand-built buttons in children.
   */
  action?: { label: string; onClick: () => void; icon?: ReactNode; disabled?: boolean };
  /** Secondary actions, rendered as buttons by the caller (after the primary one). */
  children?: ReactNode;
}

/** Empty state: what is missing and what to do next. A left-aligned block, centred in the pane. */
export function EmptyState({ icon, title, hint, action, children }: Props) {
  return (
    <div className="flex flex-1 items-center justify-center px-8 py-8">
      <div className="flex max-w-[46ch] flex-col items-start gap-2 border-l-2 border-grid pl-4">
        {icon && <div className="text-subtle">{icon}</div>}
        <div className="text-[15px] font-semibold">{title}</div>
        {hint && <p className="text-[13px] leading-relaxed text-muted">{hint}</p>}
        {(action || children) && (
          <div className="mt-1 flex flex-wrap items-center gap-2">
            {action && (
              <Button size="sm" variant="primary" disabled={action.disabled} onClick={action.onClick}>
                {action.icon}
                {action.label}
              </Button>
            )}
            {children}
          </div>
        )}
      </div>
    </div>
  );
}
