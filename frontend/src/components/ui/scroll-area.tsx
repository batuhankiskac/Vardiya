import { forwardRef, type HTMLAttributes } from "react";
import { cn } from "../../lib/cn";

/** A scroll container with thin scrollbars; native scrolling keeps it fast. */
export const ScrollArea = forwardRef<HTMLDivElement, HTMLAttributes<HTMLDivElement>>(function ScrollArea(
  { className, ...props },
  ref,
) {
  return <div ref={ref} className={cn("scroll-thin min-h-0 overflow-auto", className)} {...props} />;
});
