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
  const text = shown.replace(",", ".") === String(value) ? shown : String(value);
  return (
    <Input
      {...props}
      type="text"
      inputMode="decimal"
      value={text}
      onBlur={(e) => {
        closed.current = false;
        onBlur?.(e);
      }}
      onKeyDown={(e) => {
        const { selectionStart, selectionEnd, value } = e.currentTarget;
        if (selectionStart !== value.length || selectionEnd !== value.length) closed.current = false; // edits, or types anew
      }}
      onChange={(e) => {
        const raw = e.target.value;
        const atEnd = raw.startsWith(text) && raw.length > text.length;
        if (closed.current && atEnd) return;
        closed.current = false;
        if (/[/-]/.test(raw) && raw.replace(/[/-]/, "") === text) {
          closed.current = atEnd && /\d/.test(text);
          return;
        }
        const typed = raw.replace(/[/-].*$/, "").trim(); // pasted: "3,42 / 4" from a transcript
        if (!/^\d*[.,]?\d*$/.test(typed)) return;
        setShown(typed);
        onChange(typed.replace(",", "."));
      }}
    />
  );
}
