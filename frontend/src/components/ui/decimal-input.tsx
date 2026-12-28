import { useState, type InputHTMLAttributes } from "react";
import { Input } from "./input";

/**
 * Text field for a number, written with a point or a comma; onChange gets it with a point.
 * A field of type "number" drops the comma in a browser whose language has a point: "2,5"
 * became 25.
 */
export function DecimalInput({ value, onChange, ...props }: Omit<InputHTMLAttributes<HTMLInputElement>, "type" | "value" | "onChange"> & { value: string | number; onChange: (text: string) => void }) {
  // The comma stays as it was typed: writing a point over it would move the cursor to the end.
  const [shown, setShown] = useState("");
  return (
    <Input
      {...props}
      type="text"
      inputMode="decimal"
      value={shown.replace(",", ".") === String(value) ? shown : value}
      onChange={(e) => {
        const text = e.target.value.replace(/\/.*$/, "").trim(); // "3,42 / 4" from a transcript
        if (!/^\d*[.,]?\d*$/.test(text)) return;
        setShown(text);
        onChange(text.replace(",", "."));
      }}
    />
  );
}
