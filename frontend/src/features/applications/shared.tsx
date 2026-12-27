import { useEffect, useState, type ReactNode } from "react";
import { AlertCircle, AlertTriangle } from "lucide-react";
import { Button } from "../../components/ui/button";
import { cn } from "../../lib/cn";
import { t, useT } from "../../i18n";
import type { apply } from "../../lib/api";

/** Label of the profile variant recorded on an application (the main profile when empty/main). */
export function variantLabel(variant?: string | null): string {
  const slug = (variant ?? "").trim();
  return !slug || slug === "main" ? t("applications.shared.mainProfile") : slug;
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
  const t = useT();
  const [asking, setAsking] = useState(false);
  // The pressed button makes room for the question and comes back: the keyboard focus follows.
  const [cancelled, setCancelled] = useState(false);
  // Something else runs by now: the question is out of date.
  useEffect(() => {
    if (disabled) setAsking(false);
  }, [disabled]);
  if (asking && !disabled) {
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
          {t("applications.shared.confirmRegen")}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          autoFocus
          onClick={() => {
            setCancelled(true);
            setAsking(false);
          }}
        >
          {t("common.cancel")}
        </Button>
      </span>
    );
  }
	return (
		<Button size="sm" variant="outline" autoFocus={cancelled} disabled={disabled} title={title} onClick={() => (needsConfirm ? setAsking(true) : onConfirm())}>
			{children}
		</Button>
	);
}
