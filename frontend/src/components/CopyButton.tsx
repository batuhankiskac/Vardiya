import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { Button } from "./ui/button";
import { copyText } from "../lib/clipboard";
import { useT } from "../i18n";

/** Copies text with a short "copied" confirmation; disabled when empty. `label` defaults to common.copy. */
export function CopyButton({ text, label, disabled }: { text: string; label?: string; disabled?: boolean }) {
  const t = useT();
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
      {done ? t("common.copied") : (label ?? t("common.copy"))}
    </Button>
  );
}
