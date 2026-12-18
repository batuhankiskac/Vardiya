import { useState, type ReactNode } from "react";
import { AlertCircle, AlertTriangle, Check, Copy } from "lucide-react";
import { Button } from "../../components/ui/button";
import { copyText } from "../../lib/clipboard";
import { cn } from "../../lib/cn";
import type { apply } from "../../lib/api";

/** Label of the profile variant recorded on an application ("Ana profil" when empty/main). */
export function variantLabel(variant?: string | null): string {
  const slug = (variant ?? "").trim();
  return !slug || slug === "main" ? "Ana profil" : slug;
}

/** Validator flags of one text, errors first. */
export function Flags({ flags }: { flags: apply.Flag[] | null | undefined }) {
  const list = [...(flags ?? [])].sort((a, b) => (a.severity === b.severity ? 0 : a.severity === "error" ? -1 : 1));
  if (list.length === 0) return null;
  return (
    <ul className="mt-1 space-y-0.5">
      {list.map((f, i) => (
        <li key={i} className={cn("selectable flex items-start gap-1.5 text-[12px]", f.severity === "error" ? "text-danger" : "text-warning")}>
          {f.severity === "error" ? <AlertCircle size={12} className="mt-[1px] shrink-0" /> : <AlertTriangle size={12} className="mt-[1px] shrink-0" />}
          <span>{f.message}</span>
        </li>
      ))}
    </ul>
  );
}

/** Two-step button for actions that discard the user's edits. */
export function ConfirmButton({
  children,
  onConfirm,
  warn,
  needsConfirm = true,
  disabled,
  title,
}: {
  children: ReactNode;
  onConfirm: () => void;
  warn: string;
  needsConfirm?: boolean;
  disabled?: boolean;
  title?: string;
}) {
  const [asking, setAsking] = useState(false);
  if (asking) {
    return (
      <span className="inline-flex items-center gap-1.5 text-[12px]">
        <span className="text-warning">{warn}</span>
        <Button
          size="sm"
          variant="danger"
          onClick={() => {
            setAsking(false);
            onConfirm();
          }}
        >
          Evet, yeniden oluştur
        </Button>
        <Button size="sm" variant="ghost" onClick={() => setAsking(false)}>
          Vazgeç
        </Button>
      </span>
    );
  }
  return (
    <Button size="sm" variant="outline" disabled={disabled} title={title} onClick={() => (needsConfirm ? setAsking(true) : onConfirm())}>
      {children}
    </Button>
  );
}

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
