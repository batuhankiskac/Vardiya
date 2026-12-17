import { forwardRef, type ButtonHTMLAttributes } from "react";
import { cn } from "../../lib/cn";

type Variant = "primary" | "secondary" | "ghost" | "outline" | "danger";
type Size = "sm" | "md" | "icon";

const variants: Record<Variant, string> = {
  primary: "bg-lacivert text-accent-fg hover:bg-lacivert/90",
  secondary: "bg-hover text-ink hover:bg-selected",
  ghost: "text-muted hover:bg-hover hover:text-ink",
  outline: "border border-grid-strong/70 text-ink hover:bg-hover",
  danger: "border border-grid-strong/70 text-risk hover:bg-risk/10",
};

const sizes: Record<Size, string> = {
  sm: "h-6 px-2 text-[12px] gap-1",
  md: "h-7 px-2.5 text-[13px] gap-1.5",
  icon: "h-7 w-7 justify-center",
};

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?: Size;
  active?: boolean;
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { className, variant = "secondary", size = "md", active, type = "button", ...props },
  ref,
) {
  return (
    <button
      ref={ref}
      type={type}
      className={cn(
        "inline-flex shrink-0 items-center rounded-sm font-semibold whitespace-nowrap transition-colors duration-100",
        "disabled:pointer-events-none disabled:opacity-45 cursor-default",
        variants[variant],
        sizes[size],
        active && "bg-accent-soft text-lacivert",
        className,
      )}
      {...props}
    />
  );
});
