import { forwardRef, type InputHTMLAttributes } from "react";
import { cn } from "../../lib/cn";

export const Input = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(function Input(
  { className, ...props },
  ref,
) {
  return (
    <input
      ref={ref}
      className={cn(
        "h-7 w-full rounded-md border border-border bg-elevated px-2 text-[13px] text-fg",
        "placeholder:text-subtle outline-none focus:border-accent focus:ring-2 focus:ring-accent/20",
        "select-text",
        className,
      )}
      {...props}
    />
  );
});
