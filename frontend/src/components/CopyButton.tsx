import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { Button } from "./ui/button";
import { copyText } from "../lib/clipboard";

/** Copies text with a short "Kopyalandı" confirmation; disabled when empty. */
export function CopyButton({ text, label = "Kopyala", disabled }: { text: string; label?: string; disabled?: boolean }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      size="sm"
      variant="ghost"
      disabled={disabled || !text.trim()}
      onClick={() =>
        copyText(text).then((ok) => {
          setDone(ok);
          setTimeout(() => setDone(false), 1500);
        })
      }
    >
      {done ? <Check size={12} /> : <Copy size={12} />}
      {done ? "Kopyalandı" : label}
    </Button>
  );
}
