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
        // Full width unless the caller sets a width (cn does not merge conflicting classes).
        !/(^|\s)(w-|flex-1)/.test(className ?? "") && "w-full",
        "h-7 rounded-sm border border-grid-strong/70 bg-field px-2 text-[13px] text-ink",
        "placeholder:text-subtle focus:border-lacivert",
        "select-text",
        className,
      )}
      {...props}
    />
  );
});
