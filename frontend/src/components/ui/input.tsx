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
        "h-7 w-full rounded-sm border border-grid-strong/70 bg-field px-2 text-[13px] text-ink",
        "placeholder:text-subtle focus:border-lacivert",
        "select-text",
        className,
      )}
      {...props}
    />
  );
});
