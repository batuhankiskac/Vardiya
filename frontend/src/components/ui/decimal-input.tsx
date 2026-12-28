import type { InputHTMLAttributes } from "react";
import { Input } from "./input";

/**
 * Text field for a number with decimals, written with a point or a comma. A field of type
 * "number" drops the comma in a browser whose language has a point: "2,5" became 25.
 */
export function DecimalInput({ onChange, ...props }: Omit<InputHTMLAttributes<HTMLInputElement>, "type" | "onChange"> & { onChange: (text: string) => void }) {
  return (
    <Input
      {...props}
      type="text"
      inputMode="decimal"
      onChange={(e) => {
        const text = e.target.value.trim().replace(",", ".");
        if (/^\d*\.?\d*$/.test(text)) onChange(text);
      }}
    />
  );
}
