import { useRef, useState, type InputHTMLAttributes } from "react";
import { Input } from "./input";

/**
 * Text field for a number, written with a point or a comma; onChange gets it with a point.
 * A field of type "number" drops the comma in a browser whose language has a point: "2,5"
 * became 25.
 */
export function DecimalInput({ value, onChange, onBlur, ...props }: Omit<InputHTMLAttributes<HTMLInputElement>, "type" | "value" | "onChange"> & { value: string | number; onChange: (text: string) => void }) {
  // The comma stays as it was typed: writing a point over it would move the cursor to the end.
  const [shown, setShown] = useState("");
  // Behind a refused "/" or "-" the digits are of another number: "3,42/4" is not 3,424.
  const closed = useRef(false);
  return (
    <Input
      {...props}
      type="text"
      inputMode="decimal"
      value={shown.replace(",", ".") === String(value) ? shown : value}
      onBlur={(e) => {
        closed.current = false;
        onBlur?.(e);
      }}
      onChange={(e) => {
        const raw = e.target.value;
        if (closed.current && raw.startsWith(e.target.defaultValue) && raw.length > e.target.defaultValue.length) return;
        closed.current = /\d\s*[/-]/.test(raw);
        const text = raw.replace(/[/-].*$/, "").trim(); // "3,42 / 4" from a transcript
        if (!/^\d*[.,]?\d*$/.test(text)) return;
        setShown(text);
        onChange(text.replace(",", "."));
      }}
    />
  );
}
